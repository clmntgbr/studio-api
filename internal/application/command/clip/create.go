package clip

import (
	"context"
	"fmt"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type CreateCommand struct {
	OwnerUserID   uuid.UUID
	MediaFileID   uuid.UUID
	SourceStartMs int64
	SourceEndMs   int64
	Title         *string
}

type CreateHandler struct {
	clips domainclip.WriteRepository
	media domainmedia.WriteRepository
	clock port.Clock
}

func NewCreateHandler(clips domainclip.WriteRepository, media domainmedia.WriteRepository, clock port.Clock) *CreateHandler {
	return &CreateHandler{clips: clips, media: media, clock: clock}
}

func (h *CreateHandler) Handle(ctx context.Context, cmd CreateCommand) (*domainclip.Clip, error) {
	if cmd.SourceEndMs <= cmd.SourceStartMs {
		return nil, apperr.Invalid("sourceEndMs must be greater than sourceStartMs")
	}
	if _, err := mediacmd.RequireOwned(ctx, h.media, cmd.MediaFileID, cmd.OwnerUserID); err != nil {
		return nil, err
	}
	c := domainclip.New(h.clock, cmd.MediaFileID, cmd.SourceStartMs, cmd.SourceEndMs, "manual")
	c.Title = cmd.Title
	c.Selected = true
	if err := h.clips.Save(ctx, c); err != nil {
		return nil, fmt.Errorf("create clip: %w", err)
	}
	return c, nil
}
