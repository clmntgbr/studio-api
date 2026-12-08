package media

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	mediacmd "go-api/internal/application/command/media"
	"go-api/internal/application/messaging"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

// EnqueueTextHandler starts text detection after media.transcribed.v1.
type EnqueueTextHandler struct {
	tx     port.TxManager
	jobs   port.JobPublisher
	media  domainmedia.WriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewEnqueueTextHandler(
	tx port.TxManager,
	jobs port.JobPublisher,
	media domainmedia.WriteRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *EnqueueTextHandler {
	return &EnqueueTextHandler{tx: tx, jobs: jobs, media: media, outbox: outbox, clock: clock}
}

func (h *EnqueueTextHandler) Handle(ctx context.Context, payload []byte) error {
	var evt domainmedia.MediaTranscribed
	if err := json.Unmarshal(payload, &evt); err != nil {
		return messaging.NonRetryable(err)
	}
	if evt.MediaID == "" || evt.WordsKey == "" {
		return messaging.NonRetryable(fmt.Errorf("media.transcribed payload missing mediaId or wordsKey"))
	}
	mediaID, err := uuid.Parse(evt.MediaID)
	if err != nil {
		return messaging.NonRetryable(err)
	}
	cfg, err := h.media.GetConfiguration(ctx, mediaID)
	if err != nil {
		return messaging.Retryable(err)
	}
	if cfg == nil {
		cfg = domainmedia.DefaultConfiguration(h.clock, mediaID)
	}
	now := time.Now().UTC()
	if !mediacmd.TextDetectionEnabled(cfg) {
		// Optional step — skip + re-evaluate ready (llm may already be done).
		if err := mediacmd.SkipStep(ctx, h.clock, h.media, mediaID, domainmedia.StepText, now); err != nil {
			return messaging.Retryable(err)
		}
		if err := mediacmd.TryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, mediaID); err != nil {
			return messaging.Retryable(err)
		}
		return nil
	}
	lang := evt.Language
	if err := mediacmd.QueueStep(ctx, h.clock, h.media, mediaID, domainmedia.StepText, now); err != nil {
		return messaging.Retryable(err)
	}
	attempt := 1
	if step, err := h.media.GetStep(ctx, mediaID, domainmedia.StepText); err == nil && step != nil {
		attempt = mediacmd.EffectiveStepAttempt(step.Attempt)
	}
	if err := h.jobs.PublishTextJob(ctx, evt.MediaID, evt.WordsKey, port.TextJobOptions{
		Language:           lang,
		DetectionLevel:     cfg.DetectionLevel,
		FillersEnabled:     cfg.FillersEnabled,
		RepetitionsEnabled: cfg.RepetitionsEnabled,
		FalseStartsEnabled: cfg.FalseStartsEnabled,
		Attempt:            attempt,
	}); err != nil {
		return messaging.Retryable(err)
	}
	return nil
}
