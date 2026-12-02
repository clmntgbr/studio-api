package port

import (
	"context"
	"time"

	"go-api/internal/domain/event"

	"github.com/google/uuid"
)

type OutboxMessage struct {
	ID          uuid.UUID
	AggregateID string
	EventType   string
	Payload     []byte
	CreatedAt   time.Time
	PublishedAt *time.Time
}

type OutboxRepository interface {
	StoreEvents(ctx context.Context, events []event.DomainEvent) error
	// RelayBatch locks up to limit unpublished rows (SKIP LOCKED), publishes each via
	// fn inside the same transaction, then sets published_at for messages fn accepted.
	// A crash after publish and before commit may redeliver the event (consumer dedup).
	RelayBatch(ctx context.Context, limit int, fn func(OutboxMessage) error) error
}
