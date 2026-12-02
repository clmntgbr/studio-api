package render

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

func requireMediaOwned(ctx context.Context, media domainmedia.WriteRepository, mediaID, owner uuid.UUID) error {
	_, err := mediacmd.RequireOwned(ctx, media, mediaID, owner)
	return err
}

// RequireRenderOwned loads a render only when its media belongs to owner.
func RequireRenderOwned(ctx context.Context, media domainmedia.WriteRepository, renders domainrender.ReadRepository, renderID, owner uuid.UUID) (*domainrender.Render, error) {
	r, err := renders.FindByID(ctx, renderID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, domainrender.ErrNotFound
	}
	if err := requireMediaOwned(ctx, media, r.MediaFileID, owner); err != nil {
		return nil, err
	}
	return r, nil
}

// RequireBatchOwned loads a batch only when its media belongs to owner.
func RequireBatchOwned(ctx context.Context, media domainmedia.WriteRepository, renders domainrender.ReadRepository, batchID, owner uuid.UUID) (*domainrender.Batch, error) {
	b, err := renders.GetBatchByID(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, domainrender.ErrNotFound
	}
	if err := requireMediaOwned(ctx, media, b.MediaFileID, owner); err != nil {
		return nil, err
	}
	return b, nil
}
