package subtitlestyle

import (
	"context"

	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type ListQuery struct {
	OwnerUserID uuid.UUID
}

type ListHandler struct {
	repo domainsubtitlestyle.ReadRepository
}

func NewListHandler(repo domainsubtitlestyle.ReadRepository) *ListHandler {
	return &ListHandler{repo: repo}
}

func (h *ListHandler) Handle(ctx context.Context, q ListQuery) ([]domainsubtitlestyle.Style, error) {
	return h.repo.List(ctx, q.OwnerUserID)
}
