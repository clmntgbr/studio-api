package render

import (
	"context"
	"errors"
	"time"

	mediacmd "go-api/internal/application/command/media"
	"go-api/internal/application/realtime"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

type ApplyResultCommand struct {
	RenderID    uuid.UUID
	OutputKey   string
	OutputParts []string
	DurationMs  int64
	SizeBytes   int64
}

type ApplyResultHandler struct {
	renders   domainrender.WriteRepository
	media     domainmedia.WriteRepository
	publisher *realtime.Publisher
	clock     port.Clock
}

func NewApplyResultHandler(
	renders domainrender.WriteRepository,
	media domainmedia.WriteRepository,
	transport port.RealtimePublisher,
	clock port.Clock,
) *ApplyResultHandler {
	var pub *realtime.Publisher
	if transport != nil {
		pub = realtime.NewPublisher(transport)
	}
	return &ApplyResultHandler{renders: renders, media: media, publisher: pub, clock: clock}
}

type FailCommand struct {
	RenderID uuid.UUID
	Message  string
}

func (h *ApplyResultHandler) Fail(ctx context.Context, cmd FailCommand) error {
	r, err := h.renders.GetByID(ctx, cmd.RenderID)
	if err != nil {
		return err
	}
	if r == nil {
		return domainrender.ErrNotFound
	}
	if r.Status == domainrender.StatusCompleted || r.Status == domainrender.StatusCancelled || r.Status == domainrender.StatusFailed {
		return nil
	}
	now := time.Now().UTC()
	r.Status = domainrender.StatusFailed
	msg := cmd.Message
	if msg == "" {
		msg = "render failed"
	}
	r.ErrorMessage = &msg
	r.CompletedAt = &now
	if err := h.renders.Update(ctx, r); err != nil {
		return err
	}
	_ = h.syncBatch(ctx, r.BatchID, now)
	_ = finishRenderStepIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, r.MediaFileID, now, msg)
	_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, r.MediaFileID)
	h.publish(ctx, realtime.ActionRenderFailed, r, map[string]any{
		"renderId": r.ID.String(),
		"batchId":  r.BatchID.String(),
		"message":  msg,
	})
	return nil
}

func (h *ApplyResultHandler) Handle(ctx context.Context, cmd ApplyResultCommand) error {
	r, err := h.renders.GetByID(ctx, cmd.RenderID)
	if err != nil {
		return err
	}
	if r == nil {
		return domainrender.ErrNotFound
	}
	if r.Status == domainrender.StatusCompleted || r.Status == domainrender.StatusCancelled {
		return nil
	}
	now := time.Now().UTC()
	r.Status = domainrender.StatusCompleted
	r.Progress = 100
	key := cmd.OutputKey
	r.StorageKey = &key
	r.OutputParts = append([]string(nil), cmd.OutputParts...)
	if cmd.DurationMs > 0 {
		d := cmd.DurationMs
		r.DurationMs = &d
	}
	if cmd.SizeBytes > 0 {
		s := cmd.SizeBytes
		r.SizeBytes = &s
	}
	r.CompletedAt = &now
	if r.StartedAt == nil {
		r.StartedAt = &now
	}
	if err := h.renders.Update(ctx, r); err != nil {
		return errors.New("failed to apply render result")
	}
	_ = h.syncBatch(ctx, r.BatchID, now)
	_ = finishRenderStepIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, r.MediaFileID, now, "")
	_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, r.MediaFileID)
	h.publish(ctx, realtime.ActionRenderCompleted, r, map[string]any{
		"renderId": r.ID.String(),
		"batchId":  r.BatchID.String(),
	})
	return nil
}

func (h *ApplyResultHandler) syncBatch(ctx context.Context, batchID uuid.UUID, at time.Time) error {
	return syncBatchStatus(ctx, h.renders, batchID, at)
}

// syncBatchStatus recomputes batch status/progress from member encodes.
func syncBatchStatus(ctx context.Context, renders domainrender.WriteRepository, batchID uuid.UUID, at time.Time) error {
	if renders == nil || batchID == uuid.Nil {
		return nil
	}
	batch, err := renders.GetBatchByID(ctx, batchID)
	if err != nil || batch == nil {
		return err
	}
	outputs, err := renders.ListOutputsByBatch(ctx, batchID)
	if err != nil {
		return err
	}
	status, progress := domainrender.AggregateStatus(outputs)
	batch.Status = status
	batch.Progress = progress
	if status == domainrender.StatusCompleted || status == domainrender.StatusFailed {
		batch.CompletedAt = &at
		var failMsgs []string
		for _, o := range outputs {
			switch o.Status {
			case domainrender.StatusFailed, domainrender.StatusCancelled:
				if o.ErrorMessage != nil && *o.ErrorMessage != "" {
					failMsgs = append(failMsgs, *o.ErrorMessage)
				}
			}
		}
		if len(failMsgs) > 0 && status == domainrender.StatusFailed {
			msg := failMsgs[0]
			batch.ErrorMessage = &msg
		} else if len(failMsgs) > 0 && status == domainrender.StatusCompleted {
			msg := "partial: some encodes failed"
			batch.ErrorMessage = &msg
		}
	}
	return renders.UpdateBatch(ctx, batch)
}

// finishRenderStepIfIdle closes the media "render" step once no encodes remain in flight.
// failedMsg empty → completed; non-empty → failed (last terminal event when idle).
func finishRenderStepIfIdle(
	ctx context.Context,
	clk port.Clock,
	media domainmedia.WriteRepository,
	hasInFlight func(context.Context, uuid.UUID) (bool, error),
	mediaID uuid.UUID,
	at time.Time,
	failedMsg string,
) error {
	if media == nil || mediaID == uuid.Nil || hasInFlight == nil {
		return nil
	}
	busy, err := hasInFlight(ctx, mediaID)
	if err != nil || busy {
		return err
	}
	if failedMsg != "" {
		return mediacmd.FailStep(ctx, clk, media, mediaID, domainmedia.StepRender, at, failedMsg)
	}
	return mediacmd.CompleteStep(ctx, clk, media, mediaID, domainmedia.StepRender, at)
}

func (h *ApplyResultHandler) publish(ctx context.Context, action string, r *domainrender.Render, payload map[string]any) {
	if h.publisher == nil || r == nil {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	payload["mediaFileId"] = r.MediaFileID.String()
	_ = h.publisher.ToMedia(ctx, realtime.EntityRender, action, r.MediaFileID.String(), payload)
}
