package studiojobs

import (
	"context"
	"fmt"
	"time"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/studio/envelope"

	"github.com/google/uuid"
)

// Results of the media pipeline jobs: fetch, probe, audio, proxy, waveform, silence.

type fetchOutput struct {
	SourceKey string `json:"sourceKey"`
	SizeBytes int64  `json:"sizeBytes"`
	Title     string `json:"title"`
}

type probeOutput struct {
	DurationMs    int64  `json:"durationMs"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	FPSNum        int    `json:"fpsNum"`
	FPSDen        int    `json:"fpsDen"`
	VideoCodec    string `json:"videoCodec"`
	AudioCodec    string `json:"audioCodec"`
	AudioChannels int    `json:"audioChannels"`
}

type audioOutput struct {
	AnalysisKey      string `json:"analysisKey"`
	TranscriptionKey string `json:"transcriptionKey"`
	MasterKey        string `json:"masterKey"`
}

type proxyOutput struct {
	ProxyKey string `json:"proxyKey"`
}

type waveformOutput struct {
	PeaksKey string `json:"peaksKey"`
}

type silenceInterval struct {
	StartMs int64 `json:"startMs"`
	EndMs   int64 `json:"endMs"`
}

type silenceOutput struct {
	DetectionsKey         string            `json:"detectionsKey"`
	NoiseFloorDb          float64           `json:"noiseFloorDb"`
	CalculatedThresholdDb float64           `json:"calculatedThresholdDb"`
	Intervals             []silenceInterval `json:"intervals"`
}

func (c *ResultsConsumer) onFetchSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[fetchOutput](msg)
	if err != nil {
		return err
	}
	var sizePtr *int64
	if out.SizeBytes > 0 {
		sz := out.SizeBytes
		sizePtr = &sz
	}
	var titlePtr *string
	if out.Title != "" {
		t := out.Title
		titlePtr = &t
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.markReady.Handle(hCtx, mediacmd.MarkSourceReadyCommand{
		MediaID:   mediaID,
		SourceKey: out.SourceKey,
		SizeBytes: sizePtr,
		Title:     titlePtr,
	})
}

func (c *ResultsConsumer) onFetchFailed(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	hCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.markFail.Handle(hCtx, mediacmd.MarkFetchFailedCommand{MediaID: mediaID})
}

func (c *ResultsConsumer) onProbeSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[probeOutput](msg)
	if err != nil {
		return err
	}
	fps := 0.0
	if out.FPSDen > 0 {
		fps = float64(out.FPSNum) / float64(out.FPSDen)
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyProbe.Handle(hCtx, mediacmd.ApplyProbeResultCommand{
		MediaID:    mediaID,
		DurationMs: out.DurationMs,
		Width:      out.Width,
		Height:     out.Height,
		FPS:        fps,
		VideoCodec: out.VideoCodec,
		AudioCodec: out.AudioCodec,
		HasAudio:   out.AudioChannels > 0,
	})
}

func (c *ResultsConsumer) onAudioSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[audioOutput](msg)
	if err != nil {
		return err
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyAudio.Handle(hCtx, mediacmd.ApplyAudioResultCommand{
		MediaID:          mediaID,
		AnalysisKey:      out.AnalysisKey,
		TranscriptionKey: out.TranscriptionKey,
		MasterKey:        out.MasterKey,
	})
}

func (c *ResultsConsumer) onProxySucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[proxyOutput](msg)
	if err != nil {
		return err
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyProxy.Handle(hCtx, mediacmd.ApplyProxyResultCommand{
		MediaID:  mediaID,
		ProxyKey: out.ProxyKey,
	})
}

func (c *ResultsConsumer) onWaveformSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[waveformOutput](msg)
	if err != nil {
		return err
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyWave.Handle(hCtx, mediacmd.ApplyWaveformResultCommand{
		MediaID:  mediaID,
		PeaksKey: out.PeaksKey,
	})
}

func (c *ResultsConsumer) onSilenceSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[silenceOutput](msg)
	if err != nil {
		return err
	}
	intervals := make([]domainmedia.SilenceInterval, 0, len(out.Intervals))
	for _, iv := range out.Intervals {
		intervals = append(intervals, domainmedia.SilenceInterval{StartMs: iv.StartMs, EndMs: iv.EndMs})
	}
	hCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return c.applySilence.Handle(hCtx, mediacmd.ApplySilenceResultCommand{
		MediaID:               mediaID,
		Attempt:               msg.Attempt,
		DetectionsKey:         out.DetectionsKey,
		NoiseFloorDb:          out.NoiseFloorDb,
		CalculatedThresholdDb: out.CalculatedThresholdDb,
		Intervals:             intervals,
	})
}
