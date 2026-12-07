package timeline

import (
	"context"
	"errors"
	"fmt"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	domaintimeline "go-api/internal/domain/timeline"

	"github.com/google/uuid"
)

type ValidateCommand struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
	Version     int
}

type ValidateHandler struct {
	timelines domaintimeline.WriteRepository
	timelineR domaintimeline.ReadRepository
	media     domainmedia.WriteRepository
	clock     port.Clock
}

func NewValidateHandler(timelines domaintimeline.WriteRepository, timelineR domaintimeline.ReadRepository, media domainmedia.WriteRepository, clock port.Clock) *ValidateHandler {
	return &ValidateHandler{timelines: timelines, timelineR: timelineR, media: media, clock: clock}
}

func (h *ValidateHandler) Handle(ctx context.Context, cmd ValidateCommand) (*domaintimeline.Timeline, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID); err != nil {
		return nil, err
	}
	head, err := h.timelineR.FindHeadByMedia(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, domaintimeline.ErrNotFound
	}
	if head.Version != cmd.Version {
		return nil, ErrStaleVersion
	}
	if head.Status == domaintimeline.StatusValidated {
		return head, nil
	}
	head.Validate(h.clock)
	if err := h.timelines.Update(ctx, head); err != nil {
		return nil, fmt.Errorf("validate timeline: %w", err)
	}
	return head, nil
}

var ErrStaleVersion = errors.New("timeline version is stale")
