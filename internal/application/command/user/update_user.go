package user

import (
	"context"
	"errors"
	"fmt"

	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"
)

type UpdateUserCommand struct {
	User      *domainuser.User
	FirstName string
	LastName  string
	Email     string
	Banned    bool
}

type UpdateUserHandler struct {
	tx     port.TxManager
	repo   domainuser.UserWriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewUpdateUserHandler(tx port.TxManager, repo domainuser.UserWriteRepository, outbox port.OutboxRepository, clock port.Clock) *UpdateUserHandler {
	return &UpdateUserHandler{tx: tx, repo: repo, outbox: outbox, clock: clock}
}

func (h *UpdateUserHandler) Handle(ctx context.Context, cmd UpdateUserCommand) error {
	if cmd.User == nil {
		return errors.New("user is required")
	}

	cmd.User.ApplyUpdate(h.clock, cmd.FirstName, cmd.LastName, cmd.Email, cmd.Banned)

	return h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.repo.Update(txCtx, cmd.User); err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		return h.outbox.StoreEvents(txCtx, cmd.User.PullEvents())
	})
}
