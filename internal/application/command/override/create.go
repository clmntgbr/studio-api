package override

import (
	"context"
	"fmt"

	"go-api/internal/application/apperr"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type CreateCommand struct {
	MediaID       uuid.UUID
	Action        string
	SourceStartMs int64
	SourceEndMs   int64
	Kind          *string
}

type CreateHandler struct {
	tx         port.TxManager
	media      domainmedia.WriteRepository
	detections domaindetection.WriteRepository
	outbox     port.OutboxRepository
	clock      port.Clock
}

func NewCreateHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	detections domaindetection.WriteRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *CreateHandler {
	return &CreateHandler{tx: tx, media: media, detections: detections, outbox: outbox, clock: clock}
}

func (h *CreateHandler) Handle(ctx context.Context, cmd CreateCommand) (*domaindetection.Override, error) {
	if cmd.SourceEndMs <= cmd.SourceStartMs {
		return nil, apperr.Invalid("sourceEndMs must be greater than sourceStartMs")
	}
	action := domaindetection.DecisionAction(cmd.Action)
	if action != domaindetection.ActionKeep && action != domaindetection.ActionRemove {
		return nil, apperr.Invalid("action must be keep or remove")
	}

	var kind *domaindetection.Kind
	if cmd.Kind != nil && *cmd.Kind != "" {
		k := domaindetection.Kind(*cmd.Kind)
		switch k {
		case domaindetection.KindSilence, domaindetection.KindFiller, domaindetection.KindRepetition,
			domaindetection.KindFalseStart, domaindetection.KindSponsor, domaindetection.KindAd:
			kind = &k
		default:
			return nil, apperr.Invalid("kind is invalid")
		}
	}

	m, err := h.media.GetByID(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, domainmedia.ErrNotFound
	}

	o := domaindetection.NewOverride(h.clock, m.ID, action, cmd.SourceStartMs, cmd.SourceEndMs, kind)
	eventKind := "override"
	if kind != nil {
		eventKind = string(*kind)
	}
	m.RecordDetectionsUpdated(h.clock, eventKind)

	err = h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.detections.SaveOverride(txCtx, o); err != nil {
			return err
		}
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return nil, fmt.Errorf("create override: %w", err)
	}
	return o, nil
}
