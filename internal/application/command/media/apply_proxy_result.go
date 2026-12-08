package media

import (
	"context"
	"errors"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type ApplyProxyResultCommand struct {
	MediaID  uuid.UUID
	ProxyKey string
}

type ApplyProxyResultHandler struct {
	tx     port.TxManager
	media  domainmedia.WriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewApplyProxyResultHandler(tx port.TxManager, media domainmedia.WriteRepository, outbox port.OutboxRepository, clock port.Clock) *ApplyProxyResultHandler {
	return &ApplyProxyResultHandler{tx: tx, media: media, outbox: outbox, clock: clock}
}

func (h *ApplyProxyResultHandler) Handle(ctx context.Context, cmd ApplyProxyResultCommand) error {
	if cmd.ProxyKey == "" {
		return errors.New("proxyKey is required")
	}
	now := time.Now().UTC()

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		m, err := h.media.GetByIDForUpdate(txCtx, cmd.MediaID)
		if err != nil {
			return err
		}
		if m == nil {
			return domainmedia.ErrNotFound
		}

		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepProxy)
		if err != nil {
			return err
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted {
			return nil
		}

		m.RecordProxyReady(h.clock, cmd.ProxyKey)
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		if err := h.media.SaveAsset(txCtx, domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindProxy, cmd.ProxyKey, nil, nil)); err != nil {
			return err
		}
		if err := completeStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepProxy, now); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return err
	}
	return tryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, cmd.MediaID)
}
