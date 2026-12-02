package timeline

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domaintimeline "go-api/internal/domain/timeline"

	"github.com/google/uuid"
)

type ListVersionsQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type ListVersionsHandler struct {
	repo  domaintimeline.ReadRepository
	media domainmedia.WriteRepository
}

func NewListVersionsHandler(repo domaintimeline.ReadRepository, media domainmedia.WriteRepository) *ListVersionsHandler {
	return &ListVersionsHandler{repo: repo, media: media}
}

func (h *ListVersionsHandler) Handle(ctx context.Context, q ListVersionsQuery) ([]domaintimeline.Timeline, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	}
	return h.repo.ListByMedia(ctx, q.MediaID)
}
