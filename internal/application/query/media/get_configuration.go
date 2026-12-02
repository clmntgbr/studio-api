package media

import (
	"context"

	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type GetConfigurationQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type GetConfigurationHandler struct {
	media domainmedia.ReadRepository
}

func NewGetConfigurationHandler(media domainmedia.ReadRepository) *GetConfigurationHandler {
	return &GetConfigurationHandler{media: media}
}

func (h *GetConfigurationHandler) Handle(ctx context.Context, q GetConfigurationQuery) (*domainmedia.Configuration, error) {
	if view, err := h.media.FindByID(ctx, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	} else if view == nil {
		return nil, domainmedia.ErrNotFound
	}
	cfg, err := h.media.GetConfiguration(ctx, q.MediaID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, domainmedia.ErrNotFound
	}
	return cfg, nil
}
