package media

import (
	"context"

	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type GetMediaQuery struct {
	ID          uuid.UUID
	OwnerUserID uuid.UUID
}

type GetMediaHandler struct {
	repo domainmedia.ReadRepository
}

func NewGetMediaHandler(repo domainmedia.ReadRepository) *GetMediaHandler {
	return &GetMediaHandler{repo: repo}
}

func (h *GetMediaHandler) Handle(ctx context.Context, q GetMediaQuery) (*domainmedia.FileView, error) {
	view, err := h.repo.FindByID(ctx, q.ID, q.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if view == nil {
		return nil, domainmedia.ErrNotFound
	}
	return view, nil
}
