package user

import (
	"context"
	"fmt"

	domainuser "go-api/internal/domain/user"
)

// GetUserByExternalIDHandler loads the write-side aggregate (used by webhook update path).
type GetUserByExternalIDHandler struct {
	repo domainuser.UserWriteRepository
}

func NewGetUserByExternalIDHandler(repo domainuser.UserWriteRepository) *GetUserByExternalIDHandler {
	return &GetUserByExternalIDHandler{repo: repo}
}

func (h *GetUserByExternalIDHandler) Handle(ctx context.Context, externalID string) (*domainuser.User, error) {
	u, err := h.repo.GetByClerkID(ctx, externalID)
	if err != nil {
		return nil, fmt.Errorf("get user by external ID: %w", err)
	}
	return u, nil
}
