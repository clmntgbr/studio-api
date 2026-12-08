package timeline

import (
	"context"

	"go-api/internal/application/apperr"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/domain/timeline/engine"
	domaintranscript "go-api/internal/domain/transcript"
)

func buildForMedia(
	ctx context.Context,
	clk port.Clock,
	media domainmedia.WriteRepository,
	detections domaindetection.ReadRepository,
	transcripts domaintranscript.ReadRepository,
	m *domainmedia.MediaFile,
) (engine.Output, error) {
	if m.DurationMs == nil || *m.DurationMs <= 0 {
		return engine.Output{}, apperr.Invalid("media duration unknown")
	}
	cfg, err := media.GetConfiguration(ctx, m.ID)
	if err != nil {
		return engine.Output{}, err
	}
	if cfg == nil {
		cfg = domainmedia.DefaultConfiguration(clk, m.ID)
	}
	dets, err := detections.ListByMedia(ctx, m.ID)
	if err != nil {
		return engine.Output{}, err
	}
	overrides, err := detections.ListOverridesByMedia(ctx, m.ID)
	if err != nil {
		return engine.Output{}, err
	}

	in := engine.Input{
		MediaID:    m.ID,
		DurationMs: *m.DurationMs,
		Config: engine.Config{
			SilenceEnabled:       cfg.SilenceEnabled,
			SilenceMinDurationMs: cfg.SilenceMinDurationMs,
			PaddingBeforeMs:      cfg.PaddingBeforeMs,
			PaddingAfterMs:       cfg.PaddingAfterMs,
			SpeechMinDurationMs:  cfg.SpeechMinDurationMs,
			CutContextMs:         cfg.CutContextMs,
			SponsorsAction:       engine.ActionRemove,
			AdsAction:            engine.ActionRemove,
		},
	}
	for _, d := range dets {
		in.Detections = append(in.Detections, engine.Detection{
			ID:            d.ID,
			Kind:          engine.DetectionKind(d.Kind),
			SourceStartMs: d.SourceStartMs,
			SourceEndMs:   d.SourceEndMs,
			Confidence:    d.Confidence,
		})
	}
	for _, o := range overrides {
		var kind *engine.DetectionKind
		if o.Kind != nil {
			k := engine.DetectionKind(*o.Kind)
			kind = &k
		}
		in.Overrides = append(in.Overrides, engine.Override{
			ID:            o.ID,
			Kind:          kind,
			Action:        engine.Action(o.Action),
			SourceStartMs: o.SourceStartMs,
			SourceEndMs:   o.SourceEndMs,
		})
	}
	if transcripts != nil {
		tr, err := transcripts.FindByMediaID(ctx, m.ID)
		if err != nil {
			return engine.Output{}, err
		}
		if tr != nil {
			words, err := transcripts.ListWords(ctx, tr.ID)
			if err != nil {
				return engine.Output{}, err
			}
			for _, w := range words {
				if w.SourceEndMs <= w.SourceStartMs {
					continue
				}
				in.SpeechSpans = append(in.SpeechSpans, engine.SpeechSpan{
					StartMs: w.SourceStartMs,
					EndMs:   w.SourceEndMs,
				})
			}
		}
	}
	return engine.Build(in), nil
}
