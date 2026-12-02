package media

import (
	"context"

	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

// RequireOwned loads media for a user-facing operation; wrong owner yields ErrNotFound.
func RequireOwned(ctx context.Context, repo domainmedia.WriteRepository, mediaID, ownerUserID uuid.UUID) (*domainmedia.MediaFile, error) {
	m, err := repo.GetByIDForOwner(ctx, mediaID, ownerUserID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, domainmedia.ErrNotFound
	}
	return m, nil
}
