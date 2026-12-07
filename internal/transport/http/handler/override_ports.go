package handler

import (
	"context"

	overridecmd "go-api/internal/application/command/override"
	domaindetection "go-api/internal/domain/detection"
)

type overrideCreateHandler interface {
	Handle(ctx context.Context, cmd overridecmd.CreateCommand) (*domaindetection.Override, error)
}

type overrideDeleteHandler interface {
	Handle(ctx context.Context, cmd overridecmd.DeleteCommand) error
}
