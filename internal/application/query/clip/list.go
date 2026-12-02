package clip

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type ListQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type ListHandler struct {
	repo  domainclip.ReadRepository
	media domainmedia.WriteRepository
}

func NewListHandler(repo domainclip.ReadRepository, media domainmedia.WriteRepository) *ListHandler {
	return &ListHandler{repo: repo, media: media}
}

func (h *ListHandler) Handle(ctx context.Context, q ListQuery) ([]domainclip.Clip, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	}
	return h.repo.ListByMedia(ctx, q.MediaID)
}
