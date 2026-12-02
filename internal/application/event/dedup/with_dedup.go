package dedup

import (
	"context"
	"encoding/json"
	"errors"

	"go-api/internal/application/messaging"
	"go-api/internal/application/registry"
	"go-api/internal/domain/port"
)

type eventIDPayload struct {
	EventID string `json:"eventId"`
}

type processedEventReleaser interface {
	port.ProcessedEventRepository
	UnmarkProcessed(ctx context.Context, eventID, handlerName string) error
}

// With wraps a handler so each (eventId, handlerName) is processed at most once.
// Mark happens before next; on handler failure the mark is released unless the error is
// *messaging.NonRetryableError — same rule as rabbitmq.Consumer.handleDelivery (retry
// queue for everything else, DLQ only for NonRetryableError or max retries).
func With(repo port.ProcessedEventRepository, handlerName string, next registry.EventHandler) registry.EventHandler {
	return func(ctx context.Context, payload []byte) error {
		var meta eventIDPayload
		if err := json.Unmarshal(payload, &meta); err != nil {
			return messaging.NonRetryable(err)
		}
		if meta.EventID == "" {
			return messaging.NonRetryable(errMissingEventID)
		}

		inserted, err := repo.MarkProcessed(ctx, meta.EventID, handlerName)
		if err != nil {
			return messaging.Retryable(err)
		}
		if !inserted {
			return nil
		}

		if err := next(ctx, payload); err != nil {
			var nonRetryable *messaging.NonRetryableError
			if !errors.As(err, &nonRetryable) {
				if releaser, ok := repo.(processedEventReleaser); ok {
					_ = releaser.UnmarkProcessed(ctx, meta.EventID, handlerName)
				}
			}
			return err
		}
		return nil
	}
}

type missingEventIDError struct{}

func (missingEventIDError) Error() string { return "missing eventId in payload" }

var errMissingEventID error = missingEventIDError{}
