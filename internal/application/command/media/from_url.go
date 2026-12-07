package media

import (
	"context"
	"fmt"

	"go-api/internal/application/apperr"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type FromURLCommand struct {
	OwnerUserID uuid.UUID
	URL         string
}

// ErrInvalidURL is returned when the URL is empty, malformed or points to a blocked host.
var ErrInvalidURL = apperr.Invalid("Invalid or blocked url")

// fromURLStore is the part of the media write side this use case needs.
type fromURLStore interface {
	domainmedia.Store
	domainmedia.ConfigStore
	domainmedia.StepStore
}

type FromURLHandler struct {
	tx        port.TxManager
	media     fromURLStore
	outbox    port.OutboxRepository
	jobs      port.MediaJobPublisher
	validator port.URLValidator
	clock     port.Clock
}

func NewFromURLHandler(
	tx port.TxManager,
	media fromURLStore,
	outbox port.OutboxRepository,
	jobs port.MediaJobPublisher,
	validator port.URLValidator,
	clock port.Clock,
) *FromURLHandler {
	return &FromURLHandler{tx: tx, media: media, outbox: outbox, jobs: jobs, validator: validator, clock: clock}
}

func (h *FromURLHandler) Handle(ctx context.Context, cmd FromURLCommand) (*domainmedia.MediaFile, error) {
	if cmd.URL == "" {
		return nil, fmt.Errorf("%w: url is required", ErrInvalidURL)
	}
	if err := h.validator.Validate(ctx, cmd.URL); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	m := domainmedia.NewFromURL(h.clock, cmd.OwnerUserID, cmd.URL, 0)
	cfg := domainmedia.DefaultConfiguration(h.clock, m.ID)
	step := domainmedia.NewProcessingStep(h.clock, m.ID, domainmedia.StepFetch)
	renderStep := domainmedia.NewProcessingStep(h.clock, m.ID, domainmedia.StepRender)

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.media.Save(txCtx, m); err != nil {
			return err
		}
		if err := h.media.SaveConfiguration(txCtx, cfg); err != nil {
			return err
		}
		if err := h.media.SaveStep(txCtx, step); err != nil {
			return err
		}
		if err := h.media.SaveStep(txCtx, renderStep); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return nil, fmt.Errorf("create media from url: %w", err)
	}

	if err := h.jobs.PublishFetchJob(ctx, m.ID.String(), cmd.URL); err != nil {
		return nil, fmt.Errorf("enqueue fetch job: %w", err)
	}
	return m, nil
}
