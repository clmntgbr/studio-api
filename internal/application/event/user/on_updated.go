package user

import (
	"context"
	"encoding/json"
	"log/slog"

	"go-api/internal/application/messaging"
	domainuser "go-api/internal/domain/user"
)

type UserUpdatedHandler struct{}

func NewUserUpdatedHandler() *UserUpdatedHandler {
	return &UserUpdatedHandler{}
}

func (h *UserUpdatedHandler) Handle(ctx context.Context, payload []byte) error {
	var evt domainuser.UserUpdated
	if err := json.Unmarshal(payload, &evt); err != nil {
		return messaging.NonRetryable(err)
	}
	slog.Info("event handled", "event_type", domainuser.EventTypeUserUpdated, "event_id", evt.ID, "user_id", evt.UserID, "clerk_id", evt.ClerkID)
	return nil
}
