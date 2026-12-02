package media

import (
	"context"
	"errors"
	"fmt"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/pipeline"

	"github.com/google/uuid"
)

type FromURLCommand struct {
	OwnerUserID uuid.UUID
	URL         string
}

type FromURLHandler struct {
	media  domainmedia.WriteRepository
	outbox port.OutboxRepository
	jobs   port.JobPublisher
	clock  port.Clock
}

func NewFromURLHandler(
	media domainmedia.WriteRepository,
	outbox port.OutboxRepository,
	jobs port.JobPublisher,
	clock port.Clock,
) *FromURLHandler {
	return &FromURLHandler{media: media, outbox: outbox, jobs: jobs, clock: clock}
}

func (h *FromURLHandler) Handle(ctx context.Context, cmd FromURLCommand) (*domainmedia.MediaFile, error) {
	if cmd.URL == "" {
		return nil, errors.New("url is required")
	}
	if err := pipeline.ValidatePublicHTTPURL(cmd.URL); err != nil {
		ce := pipeline.Classify(err)
		return nil, fmt.Errorf("invalid url: %s", ce.Message)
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
