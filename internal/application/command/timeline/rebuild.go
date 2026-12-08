package timeline

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"
	domaintranscript "go-api/internal/domain/transcript"

	"github.com/google/uuid"
)

type RebuildCommand struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type RebuildHandler struct {
	tx          port.TxManager
	media       domainmedia.WriteRepository
	detections  domaindetection.ReadRepository
	transcripts domaintranscript.ReadRepository
	timelines   domaintimeline.WriteRepository
	timelineR   domaintimeline.ReadRepository
	clock       port.Clock
}

func NewRebuildHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	detections domaindetection.ReadRepository,
	transcripts domaintranscript.ReadRepository,
	timelines domaintimeline.WriteRepository,
	timelineR domaintimeline.ReadRepository,
	clock port.Clock,
) *RebuildHandler {
	return &RebuildHandler{
		tx:          tx,
		media:       media,
		detections:  detections,
		transcripts: transcripts,
		timelines:   timelines,
		timelineR:   timelineR,
		clock:       clock,
	}
}

func (h *RebuildHandler) Handle(ctx context.Context, cmd RebuildCommand) (*domaintimeline.Timeline, engine.Output, error) {
	// Worker detections.updated passes OwnerUserID=uuid.Nil — use GetByID, not RequireOwned.
	m, err := mediacmd.LoadMedia(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, engine.Output{}, err
	}
	out, err := buildForMedia(ctx, h.clock, h.media, h.detections, h.transcripts, m)
	if err != nil {
		return nil, engine.Output{}, err
	}

	head, err := h.timelineR.FindHeadByMedia(ctx, cmd.MediaID)
	if err != nil {
		return nil, engine.Output{}, err
	}
	if head != nil && head.Fingerprint == out.Fingerprint {
		return head, out, nil
	}

	segments := mapSegments(out)
	decisions := mapDecisions(out)

	if head == nil {
		t := domaintimeline.New(h.clock, cmd.MediaID, 1, out.Fingerprint, out.DurationMs)
		err = h.tx.WithinTx(ctx, func(txCtx context.Context) error {
			return h.timelines.Save(txCtx, t, segments, decisions)
		})
		if err != nil {
			return nil, engine.Output{}, err
		}
		return t, out, nil
	}

	head.Fingerprint = out.Fingerprint
	head.DurationMs = out.DurationMs
	head.Status = domaintimeline.StatusDraft
	err = h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return h.timelines.ReplaceContents(txCtx, head, segments, decisions)
	})
	if err != nil {
		return nil, engine.Output{}, err
	}
	return head, out, nil
}

func mapSegments(out engine.Output) []domaintimeline.Segment {
	segments := make([]domaintimeline.Segment, 0, len(out.Segments))
	for _, s := range out.Segments {
		var reason *domaintimeline.CutReason
		if s.RemovedBeforeReason != nil {
			r := domaintimeline.CutReason(*s.RemovedBeforeReason)
			reason = &r
		}
		segments = append(segments, domaintimeline.Segment{
			ID:                  uuid.New(),
			SegmentIndex:        s.SegmentIndex,
			MediaFileID:         s.MediaFileID,
			SourceStartMs:       s.SourceStartMs,
			SourceEndMs:         s.SourceEndMs,
			OutputStartMs:       s.OutputStartMs,
			OutputEndMs:         s.OutputEndMs,
			RemovedBeforeReason: reason,
		})
	}
	return segments
}

func mapDecisions(out engine.Output) []domaintimeline.Decision {
	decisions := make([]domaintimeline.Decision, 0, len(out.Decisions))
	for _, d := range out.Decisions {
		decisions = append(decisions, domaintimeline.Decision{
			DetectionID: d.DetectionID,
			Action:      domaintimeline.DecisionAction(d.Action),
			Origin:      domaintimeline.DecisionOrigin(d.Origin),
			Reason:      d.Reason,
		})
	}
	return decisions
}
