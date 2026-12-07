package clip

import (
	"context"
	"fmt"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type UpdateCommand struct {
	OwnerUserID   uuid.UUID
	ClipID        uuid.UUID
	Selected      *bool
	SourceStartMs *int64
	SourceEndMs   *int64
	Title         *string
	Description   *string
	Hashtags      *[]string
}

type UpdateHandler struct {
	clips domainclip.WriteRepository
	read  domainclip.ReadRepository
	media domainmedia.WriteRepository
}

func NewUpdateHandler(
	clips domainclip.WriteRepository,
	read domainclip.ReadRepository,
	media domainmedia.WriteRepository,
) *UpdateHandler {
	return &UpdateHandler{clips: clips, read: read, media: media}
}

func (h *UpdateHandler) Handle(ctx context.Context, cmd UpdateCommand) (*domainclip.Clip, error) {
	c, err := RequireClipOwned(ctx, h.read, h.media, cmd.ClipID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if h.media != nil {
		m, err := mediacmd.RequireOwned(ctx, h.media, c.MediaFileID, cmd.OwnerUserID)
		if err != nil {
			return nil, err
		}
		if !m.Editable() {
			return nil, mediacmd.ErrMediaNotEditable
		}
	}
	if cmd.Selected != nil {
		c.Selected = *cmd.Selected
	}
	if cmd.SourceStartMs != nil {
		c.SourceStartMs = *cmd.SourceStartMs
	}
	if cmd.SourceEndMs != nil {
		c.SourceEndMs = *cmd.SourceEndMs
	}
	if c.SourceEndMs <= c.SourceStartMs {
		return nil, apperr.Invalid("sourceEndMs must be greater than sourceStartMs")
	}
	if cmd.Title != nil {
		c.Title = cmd.Title
	}
	if cmd.Description != nil {
		c.Description = cmd.Description
	}
	if cmd.Hashtags != nil {
		c.Hashtags = *cmd.Hashtags
	}
	if err := h.clips.Update(ctx, c); err != nil {
		return nil, fmt.Errorf("update clip: %w", err)
	}
	return c, nil
}
