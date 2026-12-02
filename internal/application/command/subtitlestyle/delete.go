package subtitlestyle

import (
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	"context"
	"errors"

	domainstyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type DeleteCommand struct {
	OwnerUserID uuid.UUID
	ID          uuid.UUID
}

type DeleteHandler struct {
	repo domainstyle.WriteRepository
}

func NewDeleteHandler(repo domainstyle.WriteRepository) *DeleteHandler {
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
		return errors.New("failed to delete subtitle style")
	}
	return nil
}
