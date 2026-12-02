package render

import (
	"context"
	"errors"
	"time"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

type CancelCommand struct {
	OwnerUserID uuid.UUID
	RenderID    uuid.UUID
}

type CancelHandler struct {
	renders     domainrender.WriteRepository
	rendersRead domainrender.ReadRepository
	media       domainmedia.WriteRepository
	clock       port.Clock
}

func NewCancelHandler(renders domainrender.WriteRepository, rendersRead domainrender.ReadRepository, media domainmedia.WriteRepository, clock port.Clock) *CancelHandler {
	return &CancelHandler{renders: renders, rendersRead: rendersRead, media: media, clock: clock}
}

func (h *CancelHandler) Handle(ctx context.Context, cmd CancelCommand) (*domainrender.Render, error) {
	r, err := RequireRenderOwned(ctx, h.media, h.rendersRead, cmd.RenderID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	switch r.Status {
	case domainrender.StatusCompleted, domainrender.StatusFailed, domainrender.StatusCancelled:
		return r, nil
	}
	now := time.Now().UTC()
	r.Status = domainrender.StatusCancelled
	r.CompletedAt = &now
	if err := h.renders.Update(ctx, r); err != nil {
		return nil, errors.New("failed to cancel render")
	}
	_ = syncBatchStatus(ctx, h.renders, r.BatchID, now)
	if h.media != nil && r.MediaFileID != uuid.Nil {
		if busy, err := h.renders.HasInFlightByMedia(ctx, r.MediaFileID); err == nil && !busy {
			_ = mediacmd.FailStep(ctx, h.clock, h.media, r.MediaFileID, domainmedia.StepRender, now, "cancelled")
		}
	}
	_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, r.MediaFileID)
	return r, nil
}
