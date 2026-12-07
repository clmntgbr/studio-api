package subtitlestyle

import (
	"context"
	"fmt"

	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type DeleteCommand struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type DeleteHandler struct {
	repo domainsubtitlestyle.WriteRepository
}

func NewDeleteHandler(repo domainsubtitlestyle.WriteRepository) *DeleteHandler {
	return &DeleteHandler{repo: repo}
}

func (h *DeleteHandler) Handle(ctx context.Context, cmd DeleteCommand) error {
	s, err := h.repo.GetByIDForOwner(ctx, cmd.ID, cmd.OwnerUserID)
	if err != nil {
		return err
	}
	if s == nil {
		return domainsubtitlestyle.ErrNotFound
	}
	if err := h.repo.Delete(ctx, cmd.ID); err != nil {
		return fmt.Errorf("delete subtitle style: %w", err)
	}
	return nil
}
