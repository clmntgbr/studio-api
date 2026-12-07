package subtitlestyle

import (
	"context"

	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type GetQuery struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type GetHandler struct {
	repo domainsubtitlestyle.ReadRepository
}

func NewGetHandler(repo domainsubtitlestyle.ReadRepository) *GetHandler {
	return &GetHandler{repo: repo}
}

func (h *GetHandler) Handle(ctx context.Context, q GetQuery) (*domainsubtitlestyle.Style, error) {
	s, err := h.repo.FindByID(ctx, q.ID, q.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, domainsubtitlestyle.ErrNotFound
	}
	return s, nil
}
