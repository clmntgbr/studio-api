// Package runner is the shared bootstrap of the pipeline workers (cmd/worker-*):
// RabbitMQ connection, topology, QoS, the dispatch loop and the result/progress
// envelopes. Each worker only supplies its job handlers.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"go-api/internal/studio/topology"

	amqp "github.com/rabbitmq/amqp091-go"
)

// DefaultRetryTTLMs is the retry-queue TTL used by most job queues.
const DefaultRetryTTLMs = 30000

// ErrDeliveriesClosed is returned when the broker closes a consumer's delivery channel.
var ErrDeliveriesClosed = errors.New("deliveries channel closed")

// Handler processes one delivery. It owns the ack/nack of d (usually through Finish).
type Handler func(ctx context.Context, bus *topology.Bus, d amqp.Delivery) error

// Consumer describes one job queue consumed by a worker.
type Consumer struct {
	// Job is the job type; the consumer reads queue "q."+Job.
	Job string
	// Tag is the AMQP consumer tag ("" lets the broker generate one).
	Tag string
	// Prefetch is the channel QoS and the publisher-confirm buffer. <= 0 means 1.
	Prefetch int
	// Concurrency is the number of deliveries handled at once. <= 1 handles them
	// inline, one after the other, without spawning goroutines.
	Concurrency int
	// RetryTTLMs is the TTL of the retry queue declared with the job queue.
	RetryTTLMs int
	Handle     Handler
}

// Config describes a worker process.
type Config struct {
	// Name identifies the worker in logs (e.g. "worker-silence").
	Name      string
	RabbitURL string
	Consumers []Consumer
}

// Run connects to RabbitMQ, declares the topology and consumes every queue until
// ctx is cancelled (returns nil) or a consumer fails (returns its error after
// stopping the other consumers and waiting for in-flight handlers).
func Run(ctx context.Context, cfg Config) error {
	if len(cfg.Consumers) == 0 {
		return fmt.Errorf("%s: no consumer configured", cfg.Name)
	}
	conn, err := amqp.Dial(cfg.RabbitURL)
	if err != nil {
		return fmt.Errorf("rabbitmq dial: %w", err)
	}
	defer conn.Close()

	if err := declareTopology(conn, cfg.Consumers); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	for _, c := range cfg.Consumers {
		wg.Add(1)
		go func(c Consumer) {
			defer wg.Done()
			if err := consume(ctx, conn, cfg.Name, c); err != nil {
				once.Do(func() {
					firstErr = fmt.Errorf("%s %s: %w", cfg.Name, c.Job, err)
					cancel()
				})
			}
		}(c)
	}
	wg.Wait()
	return firstErr
}

func declareTopology(conn *amqp.Connection, consumers []Consumer) error {
	setup, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("rabbitmq channel: %w", err)
	}
	defer func() { _ = setup.Close() }()

	if err := topology.DeclareExchanges(setup); err != nil {
		return err
	}
	for _, c := range consumers {
		if err := topology.DeclareJobQueue(setup, c.Job, c.RetryTTLMs); err != nil {
			return err
		}
	}
	return nil
}

func consume(ctx context.Context, conn *amqp.Connection, worker string, c Consumer) error {
	prefetch := c.Prefetch
	if prefetch <= 0 {
		prefetch = 1
	}
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("rabbitmq channel: %w", err)
	}
	defer ch.Close()

	bus, err := topology.NewBus(ch, prefetch)
	if err != nil {
		return err
	}
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return fmt.Errorf("qos: %w", err)
	}
	queue := "q." + c.Job
	deliveries, err := ch.Consume(queue, c.Tag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", queue, err)
	}

	slog.Info("worker consuming", "worker", worker, "queue", queue, "prefetch", prefetch, "concurrency", max(c.Concurrency, 1))
	err = dispatch(ctx, deliveries, c.Concurrency, func(ctx context.Context, d amqp.Delivery) error {
		return c.Handle(ctx, bus, d)
	}, func(err error) {
		slog.Error("job failed", "worker", worker, "job", c.Job, "err", err)
	})
	if err == nil {
		slog.Info("worker stopped", "worker", worker, "queue", queue)
	}
	return err
}

// dispatch reads deliveries until ctx is cancelled (returns nil) or the channel
// closes (returns ErrDeliveriesClosed). With concurrency <= 1 each delivery is
// handled inline; otherwise up to concurrency handlers run in goroutines. It
// always waits for running handlers before returning.
func dispatch(
	ctx context.Context,
	deliveries <-chan amqp.Delivery,
	concurrency int,
	handle func(context.Context, amqp.Delivery) error,
	onErr func(error),
) error {
	if concurrency <= 1 {
		for {
			select {
			case <-ctx.Done():
				return nil
			case d, ok := <-deliveries:
				if !ok {
					return ErrDeliveriesClosed
				}
				if err := handle(ctx, d); err != nil {
					onErr(err)
				}
			}
		}
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return ErrDeliveriesClosed
			}
			select {
			case <-ctx.Done():
				return nil
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(d amqp.Delivery) {
				defer wg.Done()
				defer func() { <-sem }()
				if err := handle(ctx, d); err != nil {
					onErr(err)
				}
			}(d)
		}
	}
}
