package runner

import (
	"context"
	"log/slog"

	"go-api/internal/studio/envelope"
	"go-api/internal/studio/topology"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Result is the outcome of a job, published on the results exchange by Finish.
type Result struct {
	OK     bool
	Output any
	// Code and Message describe a failure (ignored when OK).
	Code    string
	Message string
	// Retryable tells the results consumer it may run the job again.
	Retryable bool
}

// Finish publishes r for msg and acks d. When the result cannot be built or
// published, d is nacked (dead-lettered) and the error is returned.
func Finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, job string, msg *envelope.Message, r Result) error {
	corr := correlationID(msg)
	m, body, err := envelope.NewResult(job, corr, msg.MessageID, msg.Attempt, r.OK, r.Output, r.Code, r.Message, r.Retryable)
	if err != nil {
		Nack(bus, d, job)
		return err
	}
	if err := bus.PublishResult(ctx, envelope.ResultRoutingKey(job, r.OK), body, m.MessageID, corr); err != nil {
		Nack(bus, d, job)
		return err
	}
	return bus.Ack(d)
}

// PublishProgress publishes a progress event for msg.
func PublishProgress(ctx context.Context, bus *topology.Bus, job string, msg *envelope.Message, pct float64, stage, message string) error {
	corr := correlationID(msg)
	m, body, err := envelope.NewProgress(job, corr, msg.MessageID, msg.Attempt, pct, stage, message)
	if err != nil {
		return err
	}
	return bus.PublishProgress(ctx, body, m.MessageID, corr)
}

// Nack dead-letters d and logs a failed nack.
func Nack(bus *topology.Bus, d amqp.Delivery, worker string) {
	LogNackErr(worker, bus.Nack(d))
}

// LogNackErr logs a failed nack. A failed nack leaves the message unacked until
// the channel closes, so it is worth a warning but not a job failure.
func LogNackErr(worker string, err error) {
	if err != nil {
		slog.Warn("message nack failed", "worker", worker, "err", err)
	}
}

// LogProgressErr logs a failed progress publish. Progress is best-effort.
func LogProgressErr(worker string, err error) {
	if err != nil {
		slog.Warn("publish progress failed", "worker", worker, "err", err)
	}
}

// correlationID falls back to the message id when the producer left it empty.
func correlationID(msg *envelope.Message) string {
	if msg.CorrelationID == "" {
		return msg.MessageID
	}
	return msg.CorrelationID
}
