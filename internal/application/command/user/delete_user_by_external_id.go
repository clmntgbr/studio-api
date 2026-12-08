package user

import (
	"context"
	"fmt"

	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"
)

type DeleteUserByExternalIDHandler struct {
	tx     port.TxManager
	repo   domainuser.UserWriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewDeleteUserByExternalIDHandler(
	tx port.TxManager,
	repo domainuser.UserWriteRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *DeleteUserByExternalIDHandler {
	return &DeleteUserByExternalIDHandler{tx: tx, repo: repo, outbox: outbox, clock: clock}
}

func (h *DeleteUserByExternalIDHandler) Handle(ctx context.Context, externalID string) error {
	return h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		user, err := h.repo.GetByClerkID(txCtx, externalID)
		if err != nil {
			return fmt.Errorf("get user by external ID: %w", err)
		}
		if user == nil {
			return nil
		}

		user.MarkDeleted(h.clock)
		events := user.PullEvents()

		if err := h.repo.Delete(txCtx, user.ID); err != nil {
			return fmt.Errorf("delete user by external ID: %w", err)
		}

		return h.outbox.StoreEvents(txCtx, events)
	})
}
