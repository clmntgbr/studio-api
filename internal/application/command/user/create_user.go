package user

import (
	"context"
	"errors"
	"fmt"

	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"
)

type CreateUserCommand struct {
	ClerkID   string
	FirstName string
	LastName  string
	Email     string
	Banned    bool
}

type CreateUserHandler struct {
	tx     port.TxManager
	repo   domainuser.UserWriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewCreateUserHandler(tx port.TxManager, repo domainuser.UserWriteRepository, outbox port.OutboxRepository, clock port.Clock) *CreateUserHandler {
	return &CreateUserHandler{tx: tx, repo: repo, outbox: outbox, clock: clock}
}

func (h *CreateUserHandler) Handle(ctx context.Context, cmd CreateUserCommand) (*domainuser.User, error) {
	u := domainuser.NewUser(h.clock, cmd.ClerkID, cmd.FirstName, cmd.LastName, cmd.Email, cmd.Banned)

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.repo.Save(txCtx, u); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, u.PullEvents())
	})
	if err != nil {
		if errors.Is(err, domainuser.ErrConflict) {
			return nil, domainuser.ErrConflict
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	return u, nil
}
