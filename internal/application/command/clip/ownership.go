package clip

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

// RequireClipOwned loads a clip only when its media belongs to owner.
func RequireClipOwned(ctx context.Context, clips domainclip.ReadRepository, media domainmedia.WriteRepository, clipID, owner uuid.UUID) (*domainclip.Clip, error) {
	c, err := clips.FindByID(ctx, clipID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, domainclip.ErrNotFound
	}
	if _, err := mediacmd.RequireOwned(ctx, media, c.MediaFileID, owner); err != nil {
		return nil, err
	}
	return c, nil
}
