package render

import (
	"context"

	rendercmd "go-api/internal/application/command/render"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

type GetQuery struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type GetHandler struct {
	repo  domainrender.ReadRepository
	media domainmedia.WriteRepository
}

func NewGetHandler(repo domainrender.ReadRepository, media domainmedia.WriteRepository) *GetHandler {
	return &GetHandler{repo: repo, media: media}
}

func (h *GetHandler) Handle(ctx context.Context, q GetQuery) (*domainrender.Render, error) {
	return rendercmd.RequireRenderOwned(ctx, h.media, h.repo, q.ID, q.OwnerUserID)
}
