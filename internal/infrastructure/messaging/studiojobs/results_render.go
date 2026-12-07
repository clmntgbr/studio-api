package studiojobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	rendercmd "go-api/internal/application/command/render"
	"go-api/internal/studio/envelope"

	"github.com/google/uuid"
)

// Results of the render job.

func (c *ResultsConsumer) onRenderSucceeded(ctx context.Context, msg *envelope.Message) error {
	if c.applyRender == nil {
		return nil
	}
	renderID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return err
	}
	type renderOut struct {
		OutputKey   string   `json:"outputKey"`
		OutputParts []string `json:"outputParts"`
		DurationMs  int64    `json:"durationMs"`
		SizeBytes   int64    `json:"sizeBytes"`
	}
	out, err := decodeResult[renderOut](msg)
	if err != nil {
		return err
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyRender.Handle(hCtx, rendercmd.ApplyResultCommand{
		RenderID:    renderID,
		OutputKey:   out.OutputKey,
		OutputParts: out.OutputParts,
		DurationMs:  out.DurationMs,
		SizeBytes:   out.SizeBytes,
	})
}

func (c *ResultsConsumer) onRenderFailed(ctx context.Context, msg *envelope.Message) error {
	slog.Warn("render failed", "correlation_id", msg.CorrelationID)
	if c.applyRender == nil {
		return nil
	}
	renderID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return nil
	}
	errMsg := "render failed"
	var rp envelope.ResultPayload
	if err := json.Unmarshal(msg.Payload, &rp); err == nil && rp.Error != nil && rp.Error.Message != "" {
		errMsg = rp.Error.Message
	}
	hCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.applyRender.Fail(hCtx, rendercmd.FailCommand{RenderID: renderID, Message: errMsg})
}
