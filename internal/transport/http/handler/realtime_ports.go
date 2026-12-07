package handler

import (
	"context"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type realtimeConnectionCreator interface {
	CreateConnectionInfo(ctx context.Context, userID uuid.UUID, mediaID *uuid.UUID) (port.RealtimeConnection, error)
}
