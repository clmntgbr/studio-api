package handler

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
)

type minioMarkSourceReadyHandler interface {
	Handle(ctx context.Context, cmd mediacmd.MarkSourceReadyCommand) error
}
