package clip

import (
	"context"

	clipcmd "go-api/internal/application/command/clip"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type GetQuery struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type GetHandler struct {
	repo  domainclip.ReadRepository
	media domainmedia.WriteRepository
}

func NewGetHandler(repo domainclip.ReadRepository, media domainmedia.WriteRepository) *GetHandler {
	return &GetHandler{repo: repo, media: media}
}

func (h *GetHandler) Handle(ctx context.Context, q GetQuery) (*domainclip.Clip, error) {
	return clipcmd.RequireClipOwned(ctx, h.repo, h.media, q.ID, q.OwnerUserID)
}
