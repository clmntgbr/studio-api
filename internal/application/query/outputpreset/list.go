package outputpreset

import (
	"context"

	domainoutputpreset "go-api/internal/domain/outputpreset"
)

type ListHandler struct {
	repo domainoutputpreset.ReadRepository
}

func NewListHandler(repo domainoutputpreset.ReadRepository) *ListHandler {
	return &ListHandler{repo: repo}
}

func (h *ListHandler) Handle(ctx context.Context) ([]domainoutputpreset.Preset, error) {
	return h.repo.List(ctx)
}
