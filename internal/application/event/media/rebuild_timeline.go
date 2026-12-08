package media

import (
	"context"
	"encoding/json"

	timelinecmd "go-api/internal/application/command/timeline"
	"go-api/internal/application/messaging"
	"go-api/internal/application/realtime"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type RebuildTimelineHandler struct {
	rebuild   *timelinecmd.RebuildHandler
	publisher *realtime.Publisher
}

func NewRebuildTimelineHandler(
	rebuild *timelinecmd.RebuildHandler,
	transport port.RealtimePublisher,
) *RebuildTimelineHandler {
	return &RebuildTimelineHandler{
		rebuild:   rebuild,
		publisher: realtime.NewPublisher(transport),
	}
}

func (h *RebuildTimelineHandler) OnDetectionsUpdated(ctx context.Context, payload []byte) error {
	var evt domainmedia.DetectionsUpdated
	if err := json.Unmarshal(payload, &evt); err != nil {
		return messaging.NonRetryable(err)
	}
	return h.rebuildAndPublish(ctx, evt.MediaID, evt.Kind)
}

// OnTranscribed rebuilds once words exist so quiet speech is not cut as silence.
func (h *RebuildTimelineHandler) OnTranscribed(ctx context.Context, payload []byte) error {
	var evt domainmedia.MediaTranscribed
	if err := json.Unmarshal(payload, &evt); err != nil {
		return messaging.NonRetryable(err)
	}
	return h.rebuildAndPublish(ctx, evt.MediaID, "transcript")
}

func (h *RebuildTimelineHandler) rebuildAndPublish(ctx context.Context, mediaIDStr, kind string) error {
	mediaID, err := uuid.Parse(mediaIDStr)
	if err != nil {
		return messaging.NonRetryable(err)
	}
	tl, _, err := h.rebuild.Handle(ctx, timelinecmd.RebuildCommand{
		MediaID: mediaID,
	})
	if err != nil {
		return messaging.Retryable(err)
	}

	version := 0
	durationMs := int64(0)
	fingerprint := ""
	if tl != nil {
		version = tl.Version
		durationMs = tl.DurationMs
		fingerprint = tl.Fingerprint
	}

	// Always notify the editor so it can reload after config/detection rebuilds,
	// even when the fingerprint was unchanged.
	if err := h.publisher.ToMedia(ctx, realtime.EntityTimeline, realtime.ActionUpdated, mediaIDStr, map[string]any{
		"mediaId":     mediaIDStr,
		"kind":        kind,
		"version":     version,
		"durationMs":  durationMs,
		"fingerprint": fingerprint,
	}); err != nil {
		return err
	}
	return nil
}
