package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type MarkFetchFailedCommand struct {
	MediaID uuid.UUID
}

type MarkFetchFailedHandler struct {
	media domainmedia.WriteRepository
	clock port.Clock
}

func NewMarkFetchFailedHandler(media domainmedia.WriteRepository, clock port.Clock) *MarkFetchFailedHandler {
	return &MarkFetchFailedHandler{media: media, clock: clock}
}

func (h *MarkFetchFailedHandler) Handle(ctx context.Context, cmd MarkFetchFailedCommand) error {
	if cmd.MediaID == uuid.Nil {
		return errors.New("mediaId is required")
	}
	m, err := h.media.GetByID(ctx, cmd.MediaID)
	if err != nil {
		return err
	}
	if m == nil {
		return domainmedia.ErrNotFound
	}
	now := time.Now().UTC()
	if err := FailStep(ctx, h.clock, h.media, m.ID, domainmedia.StepFetch, now, "fetch failed"); err != nil {
		return err
	}
	if m.Status == domainmedia.StatusFailed || m.Status == domainmedia.StatusReady || m.Status == domainmedia.StatusProcessing {
		return nil
	}
	if err := m.MarkFailed(h.clock); err != nil {
		return err
	}
	m.UpdatedAt = now
	if err := h.media.Update(ctx, m); err != nil {
		return fmt.Errorf("mark fetch failed: %w", err)
	}
	return nil
}
