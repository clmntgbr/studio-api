package override

import (
	"context"
	"fmt"

	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type DeleteCommand struct {
	OverrideID uuid.UUID
}

type DeleteHandler struct {
	tx         port.TxManager
	media      domainmedia.WriteRepository
	detections domaindetection.WriteRepository
	detectionR domaindetection.ReadRepository
	outbox     port.OutboxRepository
	clock      port.Clock
}

func NewDeleteHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	detections domaindetection.WriteRepository,
	detectionR domaindetection.ReadRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *DeleteHandler {
	return &DeleteHandler{
		tx:         tx,
		media:      media,
		detections: detections,
		detectionR: detectionR,
		outbox:     outbox,
		clock:      clock,
	}
}

func (h *DeleteHandler) Handle(ctx context.Context, cmd DeleteCommand) error {
	o, err := h.detectionR.GetOverrideByID(ctx, cmd.OverrideID)
	if err != nil {
		return err
	}
	if o == nil {
		return domaindetection.ErrNotFound
	}

	m, err := h.media.GetByID(ctx, o.MediaFileID)
	if err != nil {
		return err
	}
	if m == nil {
		return domainmedia.ErrNotFound
	}

	eventKind := "override"
	if o.Kind != nil {
		eventKind = string(*o.Kind)
	}
	m.RecordDetectionsUpdated(h.clock, eventKind)

	err = h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.detections.DeleteOverride(txCtx, o.ID); err != nil {
			return err
		}
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return fmt.Errorf("delete override: %w", err)
	}
	return nil
}
