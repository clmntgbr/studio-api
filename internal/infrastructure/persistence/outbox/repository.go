package outbox

import (
	"context"
	"encoding/json"
	"time"

	"go-api/internal/domain/event"
	"go-api/internal/domain/port"
	"go-api/internal/infrastructure/persistence/dbtype"
	"go-api/internal/infrastructure/persistence/write"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) port.OutboxRepository {
	return &repository{db: db}
}

func (r *repository) StoreEvents(ctx context.Context, events []event.DomainEvent) error {
	if len(events) == 0 {
		return nil
	}

	rows := make([]OutboxEvent, 0, len(events))
	for _, e := range events {
		payload, err := json.Marshal(e)
		if err != nil {
			return err
		}
		eventID, err := uuid.Parse(e.EventID())
		if err != nil {
			return err
		}
		rows = append(rows, OutboxEvent{
			ID:          eventID,
			AggregateID: e.AggregateID(),
			EventType:   e.EventType(),
			Payload:     dbtype.JSONB(payload),
			CreatedAt:   e.OccurredAt(),
		})
	}

	return write.DBWithContext(ctx, r.db).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&rows).Error
}

func (r *repository) RelayBatch(ctx context.Context, limit int, fn func(port.OutboxMessage) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []OutboxEvent
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("published_at IS NULL").
			Order("created_at ASC").
			Limit(limit).
			Find(&rows).Error
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}

		publishedIDs := make([]uuid.UUID, 0, len(rows))
		var publishErr error
		for _, row := range rows {
			msg := port.OutboxMessage{
				ID:          row.ID,
				AggregateID: row.AggregateID,
				EventType:   row.EventType,
				Payload:     []byte(row.Payload),
				CreatedAt:   row.CreatedAt,
				PublishedAt: row.PublishedAt,
			}
			if err := fn(msg); err != nil {
				publishErr = err
				break
			}
			publishedIDs = append(publishedIDs, row.ID)
		}

		if len(publishedIDs) == 0 {
			return publishErr
		}

		now := time.Now().UTC()
		if err := tx.Model(&OutboxEvent{}).
			Where("id IN ?", publishedIDs).
			Update("published_at", now).Error; err != nil {
			return err
		}
		return publishErr
	})
}
