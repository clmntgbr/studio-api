package llmartifact

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainllmartifact "go-api/internal/domain/llmartifact"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type ListQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
	Kind        string
}

type ListHandler struct {
	repo  domainllmartifact.ReadRepository
	media domainmedia.WriteRepository
}

func NewListHandler(repo domainllmartifact.ReadRepository, media domainmedia.WriteRepository) *ListHandler {
	return &ListHandler{repo: repo, media: media}
}

func (h *ListHandler) Handle(ctx context.Context, q ListQuery) ([]domainllmartifact.Artifact, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	}
	if q.Kind != "" {
		return h.repo.ListByMediaAndKind(ctx, q.MediaID, q.Kind)
	}
	return h.repo.ListByMedia(ctx, q.MediaID)
}
