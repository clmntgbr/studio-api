package identity

import (
	"context"

	"go-api/internal/domain/port"
)

type FetchUserHandler struct {
	userFetcher port.IdentityProvider
}

func NewFetchUserHandler(userFetcher port.IdentityProvider) *FetchUserHandler {
	return &FetchUserHandler{userFetcher: userFetcher}
}

func (h *FetchUserHandler) Handle(ctx context.Context, externalID string) (port.IdentityUser, error) {
	return h.userFetcher.Get(ctx, externalID)
}
