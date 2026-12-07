package media

import (
	"context"
	"errors"
	"fmt"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type FromURLCommand struct {
	OwnerUserID uuid.UUID
	URL         string
}

// ErrInvalidURL is returned when the URL is empty, malformed or points to a blocked host.
var ErrInvalidURL = errors.New("invalid url")

type FromURLHandler struct {
	media     domainmedia.WriteRepository
	outbox    port.OutboxRepository
	jobs      port.JobPublisher
	validator port.URLValidator
	clock     port.Clock
}

func NewFromURLHandler(
	media domainmedia.WriteRepository,
	outbox port.OutboxRepository,
	jobs port.JobPublisher,
	validator port.URLValidator,
	clock port.Clock,
) *FromURLHandler {
	return &FromURLHandler{media: media, outbox: outbox, jobs: jobs, validator: validator, clock: clock}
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

	err := h.media.WithTransaction(ctx, func(txCtx context.Context) error {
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
		return nil, errors.New("failed to create media from url")
	}

	if err := h.jobs.PublishFetchJob(ctx, m.ID.String(), cmd.URL); err != nil {
		return nil, errors.New("failed to enqueue fetch job")
	}
	return m, nil
}
