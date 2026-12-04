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

// LoadMedia loads by id when ownerUserID is uuid.Nil (worker / event path),
// otherwise RequireOwned for HTTP user-facing commands.
func LoadMedia(ctx context.Context, repo domainmedia.WriteRepository, mediaID, ownerUserID uuid.UUID) (*domainmedia.MediaFile, error) {
	if ownerUserID == uuid.Nil {
		m, err := repo.GetByID(ctx, mediaID)
		if err != nil {
			return nil, err
		}
		if m == nil {
			return nil, domainmedia.ErrNotFound
		}
		return m, nil
	}
	return RequireOwned(ctx, repo, mediaID, ownerUserID)
}
