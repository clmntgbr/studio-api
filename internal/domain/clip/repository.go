package clip

import (
	"context"

	"github.com/google/uuid"
)

type WriteRepository interface {
	Save(ctx context.Context, c *Clip) error
	Update(ctx context.Context, c *Clip) error
	DeleteByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) error
	// ListSelectedByMediaAndOrigin returns the clips the user checked (ordered by start).
	ListSelectedByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) ([]Clip, error)
	// DeleteUnselectedByMediaAndOrigin drops every clip of that origin the user didn't check.
	DeleteUnselectedByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) error
}

type ReadRepository interface {
	ListByMedia(ctx context.Context, mediaFileID uuid.UUID) ([]Clip, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Clip, error)
}
