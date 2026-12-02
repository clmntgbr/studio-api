package subtitlestyle

import (
	"context"

	domainstyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type GetQuery struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type GetHandler struct {
	repo domainstyle.ReadRepository
}

func NewGetHandler(repo domainstyle.ReadRepository) *GetHandler {
	return &GetHandler{repo: repo}
}

func (h *GetHandler) Handle(ctx context.Context, q GetQuery) (*domainstyle.Style, error) {
	s, err := h.repo.FindByID(ctx, q.ID, q.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, domainstyle.ErrNotFound
	}
	return s, nil
}
