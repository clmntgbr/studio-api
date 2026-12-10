package handler

import (
	"context"

	overridecmd "go-api/internal/application/command/override"
	domaindetection "go-api/internal/domain/detection"

	"github.com/google/uuid"
)

type overrideCreateHandler interface {
	Handle(ctx context.Context, cmd overridecmd.CreateCommand) (*domaindetection.Override, error)
}

type overrideDeleteHandler interface {
	Handle(ctx context.Context, cmd overridecmd.DeleteCommand) error
}

type overrideListReader interface {
	ListOverridesByMedia(ctx context.Context, mediaFileID uuid.UUID) ([]domaindetection.Override, error)
}
