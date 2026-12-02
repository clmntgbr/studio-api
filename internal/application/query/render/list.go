package render

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

type ListQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type ListHandler struct {
	repo  domainrender.ReadRepository
	media domainmedia.WriteRepository
}

func NewListHandler(repo domainrender.ReadRepository, media domainmedia.WriteRepository) *ListHandler {
	return &ListHandler{repo: repo, media: media}
}

func (h *ListHandler) Handle(ctx context.Context, q ListQuery) ([]domainrender.Batch, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	}
	return h.repo.ListBatchesByMedia(ctx, q.MediaID)
}
