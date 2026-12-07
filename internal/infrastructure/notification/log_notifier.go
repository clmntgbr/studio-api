package notification

import (
	"context"
	"log/slog"

	"go-api/internal/domain/port"
)

type LogNotifier struct{}

func NewLogNotifier() port.NotificationSender {
	return &LogNotifier{}
}

func (n *LogNotifier) Send(ctx context.Context, userID, message string) error {
	slog.Info("notification", "user_id", userID, "message", message)
	return nil
}
