package user

import (
	"context"
	"encoding/json"
	"log/slog"

	"go-api/internal/application/messaging"
	domainuser "go-api/internal/domain/user"
)

type UserDeletedHandler struct{}

func NewUserDeletedHandler() *UserDeletedHandler {
	return &UserDeletedHandler{}
}

func (h *UserDeletedHandler) Handle(ctx context.Context, payload []byte) error {
	var evt domainuser.UserDeleted
	if err := json.Unmarshal(payload, &evt); err != nil {
		return messaging.NonRetryable(err)
	}
	slog.Info("event handled", "event_type", domainuser.EventTypeUserDeleted, "event_id", evt.ID, "user_id", evt.UserID, "clerk_id", evt.ClerkID)
	return nil
}
