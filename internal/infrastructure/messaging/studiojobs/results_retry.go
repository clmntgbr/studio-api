package studiojobs

import (
	"context"
	"errors"

	"go-api/internal/application/messaging"
	"go-api/internal/studio/joberr"
	"go-api/internal/studio/topology"

	amqp "github.com/rabbitmq/amqp091-go"
)

const headerRetryCount = "x-retry-count"

func retryCountFromHeaders(h amqp.Table) int {
	if h == nil {
		return 0
	}
	raw, ok := h[headerRetryCount]
	if !ok {
		return 0
	}
	switch n := raw.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func isResultsRetryable(err error) bool {
	if err == nil {
		return false
	}
	var retryable *messaging.RetryableError
	if errors.As(err, &retryable) {
		return true
	}
	var classified *joberr.ClassifiedError
	if errors.As(err, &classified) {
		return classified.Class == joberr.ErrorRetryable
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var transient interface{ Temporary() bool }
	if errors.As(err, &transient) && transient.Temporary() {
		return true
	}
	return false
}

func classifyDeliveryFailure(err error, attempts, maxRetries int) (action string) {
	if !isResultsRetryable(err) {
		return "dlq"
	}
	if attempts >= maxRetries {
		return "dlq"
	}
	return "retry"
}

func (c *ResultsConsumer) handleFailure(ctx context.Context, bus *topology.Bus, d amqp.Delivery, err error) error {
	attempts := retryCountFromHeaders(d.Headers)
	switch classifyDeliveryFailure(err, attempts, c.maxRetries) {
	case "retry":
		if pubErr := bus.PublishRetry(ctx, topology.ResultsRetryRoutingKey, d, attempts+1); pubErr != nil {
			return pubErr
		}
		return bus.Ack(d)
	default:
		return bus.Nack(d)
	}
}
