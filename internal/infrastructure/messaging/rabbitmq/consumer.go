package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go-api/internal/application/messaging"
	"go-api/internal/application/registry"
	"go-api/internal/domain/port"

	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultMaxRetries = 3

type Consumer struct {
	channel     *amqp.Channel
	topology    Topology
	registry    *registry.Registry
	concurrency int
	maxRetries  int
}

func NewConsumer(conn *Connection, reg *registry.Registry, concurrency, maxRetries int) *Consumer {
	if concurrency <= 0 {
		concurrency = 1
	}
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	return &Consumer{
		channel:     conn.Channel(),
		topology:    conn.Topology(),
		registry:    reg,
		concurrency: concurrency,
		maxRetries:  maxRetries,
	}
}

func (c *Consumer) Start(ctx context.Context) error {
	if err := c.channel.Qos(c.concurrency, 0, false); err != nil {
		return fmt.Errorf("qos: %w", err)
	}

	msgs, err := c.channel.Consume(c.topology.Queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	slog.Info("rabbitmq consumer started",
		"queue", c.topology.Queue,
		"concurrency", c.concurrency,
		"maxRetries", c.maxRetries,
		"dlq", c.topology.DLQ,
	)

	sem := make(chan struct{}, c.concurrency)
	var wg sync.WaitGroup
	defer wg.Wait() // let in-flight handlers ack/nack before the channel closes
	for {
		select {
		case <-ctx.Done():
			slog.Info("rabbitmq consumer stopped")
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}
			select {
			case <-ctx.Done():
				slog.Info("rabbitmq consumer stopped")
				return nil
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(m amqp.Delivery) {
				defer wg.Done()
				defer func() { <-sem }()
				c.handleDelivery(ctx, m)
			}(msg)
		}
	}
}

func (c *Consumer) handleDelivery(ctx context.Context, m amqp.Delivery) {
	var envelope port.EventEnvelope
	if err := json.Unmarshal(m.Body, &envelope); err != nil {
		slog.Error("invalid event envelope", "err", err)
		c.sendToDLQ(ctx, m, "invalid_envelope")
		_ = m.Ack(false)
		return
	}

	err := c.registry.Dispatch(ctx, envelope.Type, envelope.Payload)
	if err == nil {
		_ = m.Ack(false)
		return
	}

	var nonRetryable *messaging.NonRetryableError
	attempts := retryCount(m)
	if errors.As(err, &nonRetryable) || attempts >= c.maxRetries {
		slog.Error("moving event to DLQ",
			"type", envelope.Type,
			"eventId", envelope.EventID,
			"attempts", attempts,
			"err", err,
		)
		c.sendToDLQ(ctx, m, "handler_failed")
		_ = m.Ack(false)
		return
	}

	slog.Info("retryable failure, routing to retry queue",
		"type", envelope.Type,
		"eventId", envelope.EventID,
		"attempts", attempts,
		"err", err,
	)
	// Never requeue=true: dead-letter to retry queue (TTL), then back to main.
	_ = m.Nack(false, false)
}

// dlqPublishTimeout bounds the DLQ publish. The context is detached from
// cancellation so a shutdown does not drop a message we are about to ack.
const dlqPublishTimeout = 5 * time.Second

func (c *Consumer) sendToDLQ(ctx context.Context, m amqp.Delivery, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dlqPublishTimeout)
	defer cancel()

	headers := amqp.Table{}
	for k, v := range m.Headers {
		headers[k] = v
	}
	headers["x-dlq-reason"] = reason

	err := c.channel.PublishWithContext(
		ctx,
		c.topology.DLX,
		"dlq",
		false,
		false,
		amqp.Publishing{
			ContentType:  m.ContentType,
			DeliveryMode: amqp.Persistent,
			Type:         m.Type,
			Headers:      headers,
			Body:         m.Body,
		},
	)
	if err != nil {
		slog.Error("failed to publish to DLQ", "err", err)
	}
}

func retryCount(msg amqp.Delivery) int {
	death, ok := msg.Headers["x-death"].([]interface{})
	if !ok || len(death) == 0 {
		return 0
	}
	if entry, ok := death[0].(amqp.Table); ok {
		switch count := entry["count"].(type) {
		case int64:
			return int(count)
		case int32:
			return int(count)
		case int:
			return count
		case float64:
			return int(count)
		}
	}
	return 0
}
