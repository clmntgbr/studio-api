package studiojobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	detectioncmd "go-api/internal/application/command/detection"
	mediacmd "go-api/internal/application/command/media"
	rendercmd "go-api/internal/application/command/render"
	transcriptcmd "go-api/internal/application/command/transcript"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/studio/envelope"
	"go-api/internal/studio/topology"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultResultsMaxRetries = 3

// ResultsConsumer consumes studio.results (q.results) and runs shared post-source orchestration.
type ResultsConsumer struct {
	url             string
	maxRetries      int
	media           domainmedia.WriteRepository
	markReady       *mediacmd.MarkSourceReadyHandler
	markFail        *mediacmd.MarkFetchFailedHandler
	applyProbe      *mediacmd.ApplyProbeResultHandler
	applyAudio      *mediacmd.ApplyAudioResultHandler
	applyProxy      *mediacmd.ApplyProxyResultHandler
	applyWave       *mediacmd.ApplyWaveformResultHandler
	applySilence    *mediacmd.ApplySilenceResultHandler
	applyTranscript *transcriptcmd.ApplyResultHandler
	applyText       *detectioncmd.ApplyTextResultHandler
	applyLLM        *detectioncmd.ApplyLLMResultHandler
	applyScenes     *detectioncmd.ApplyScenesResultHandler
	applyReframe    *mediacmd.ApplyReframeResultHandler
	applyRender     *rendercmd.ApplyResultHandler
	clock           port.Clock
}

func NewResultsConsumer(
	rabbitURL string,
	maxRetries int,
	media domainmedia.WriteRepository,
	markReady *mediacmd.MarkSourceReadyHandler,
	markFail *mediacmd.MarkFetchFailedHandler,
	applyProbe *mediacmd.ApplyProbeResultHandler,
	applyAudio *mediacmd.ApplyAudioResultHandler,
	applyProxy *mediacmd.ApplyProxyResultHandler,
	applyWave *mediacmd.ApplyWaveformResultHandler,
	applySilence *mediacmd.ApplySilenceResultHandler,
	applyTranscript *transcriptcmd.ApplyResultHandler,
	applyText *detectioncmd.ApplyTextResultHandler,
	applyLLM *detectioncmd.ApplyLLMResultHandler,
	applyScenes *detectioncmd.ApplyScenesResultHandler,
	applyReframe *mediacmd.ApplyReframeResultHandler,
	applyRender *rendercmd.ApplyResultHandler,
	clock port.Clock,
) *ResultsConsumer {
	if maxRetries <= 0 {
		maxRetries = defaultResultsMaxRetries
	}
	return &ResultsConsumer{
		url:             rabbitURL,
		maxRetries:      maxRetries,
		media:           media,
		markReady:       markReady,
		markFail:        markFail,
		applyProbe:      applyProbe,
		applyAudio:      applyAudio,
		applyProxy:      applyProxy,
		applyWave:       applyWave,
		applySilence:    applySilence,
		applyTranscript: applyTranscript,
		applyText:       applyText,
		applyLLM:        applyLLM,
		applyScenes:     applyScenes,
		applyReframe:    applyReframe,
		applyRender:     applyRender,
		clock:           clock,
	}
}

func (c *ResultsConsumer) Start(ctx context.Context) error {
	conn, err := amqp.Dial(c.url)
	if err != nil {
		return fmt.Errorf("rabbitmq dial: %w", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	if err := topology.DeclareExchanges(ch); err != nil {
		return err
	}
	if err := topology.DeclareResultsQueue(ch, 30000); err != nil {
		return err
	}
	if err := ch.Qos(8, 0, false); err != nil {
		return err
	}

	deliveries, err := ch.Consume("q.results", "core-results", false, false, false, false, nil)
	if err != nil {
		return err
	}

	bus, err := topology.NewBus(ch, 8)
	if err != nil {
		return err
	}

	slog.Info("studio results consumer started", "queue", "q.results")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("results channel closed")
			}
			if err := c.handle(ctx, bus, d); err != nil {
				slog.Error("results handle error", "err", err)
			}
		}
	}
}

func (c *ResultsConsumer) handle(ctx context.Context, bus *topology.Bus, d amqp.Delivery) error {
	msg, err := envelope.Parse(d.Body)
	if err != nil {
		slog.Error("poison results envelope", "err", err)
		return bus.Nack(d)
	}

	var handleErr error
	switch msg.Type {
	case "result.fetch.succeeded":
		handleErr = c.onFetchSucceeded(ctx, msg)
	case "result.fetch.failed":
		handleErr = c.onFetchFailed(ctx, msg)
	case "result.probe.succeeded":
		handleErr = c.onProbeSucceeded(ctx, msg)
	case "result.audio.succeeded":
		handleErr = c.onAudioSucceeded(ctx, msg)
	case "result.proxy.succeeded":
		handleErr = c.onProxySucceeded(ctx, msg)
	case "result.waveform.succeeded":
		handleErr = c.onWaveformSucceeded(ctx, msg)
	case "result.silence.succeeded":
		handleErr = c.onSilenceSucceeded(ctx, msg)
	case "result.transcribe.succeeded":
		handleErr = c.onTranscribeSucceeded(ctx, msg)
	case "result.text.succeeded":
		handleErr = c.onTextSucceeded(ctx, msg)
	case "result.llm.succeeded":
		handleErr = c.onLLMSucceeded(ctx, msg)
	case "result.scenes.succeeded":
		handleErr = c.onScenesSucceeded(ctx, msg)
	case "result.reframe.succeeded":
		handleErr = c.onReframeSucceeded(ctx, msg)
	case "result.render.succeeded":
		handleErr = c.onRenderSucceeded(ctx, msg)
	case "result.render.failed":
		handleErr = c.onRenderFailed(ctx, msg)
	case "result.probe.failed", "result.audio.failed", "result.proxy.failed", "result.waveform.failed", "result.silence.failed", "result.transcribe.failed", "result.text.failed", "result.llm.failed", "result.scenes.failed", "result.reframe.failed":
		handleErr = c.onStepFailed(ctx, msg)
	default:
		return bus.Ack(d)
	}
	if handleErr != nil {
		slog.Error("results handling failed", "type", msg.Type, "err", handleErr)
		// Retry topology: q.results.retry (TTL) dead-letters back to q.results via studio.retry / retry.results.
		return c.handleFailure(ctx, bus, d, handleErr)
	}
	return bus.Ack(d)
}

func (c *ResultsConsumer) onStepFailed(ctx context.Context, msg *envelope.Message) error {
	slog.Warn("pipeline step failed", "type", msg.Type, "correlation_id", msg.CorrelationID)
	if c.media == nil {
		return nil
	}
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return nil
	}
	kind, ok := failedResultStepKind(msg.Type)
	if !ok {
		return nil
	}
	errMsg := "step failed"
	var rp envelope.ResultPayload
	if err := json.Unmarshal(msg.Payload, &rp); err == nil && rp.Error != nil && rp.Error.Message != "" {
		errMsg = rp.Error.Message
	}
	hCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return mediacmd.FailStep(hCtx, c.clock, c.media, mediaID, kind, time.Now().UTC(), errMsg)
}

func failedResultStepKind(msgType string) (domainmedia.StepKind, bool) {
	switch msgType {
	case "result.probe.failed":
		return domainmedia.StepProbe, true
	case "result.audio.failed":
		return domainmedia.StepAudio, true
	case "result.proxy.failed":
		return domainmedia.StepProxy, true
	case "result.waveform.failed":
		return domainmedia.StepWaveform, true
	case "result.silence.failed":
		return domainmedia.StepSilence, true
	case "result.transcribe.failed":
		return domainmedia.StepTranscribe, true
	case "result.text.failed":
		return domainmedia.StepText, true
	case "result.llm.failed":
		return domainmedia.StepLLM, true
	case "result.scenes.failed":
		return domainmedia.StepScenes, true
	case "result.reframe.failed":
		return domainmedia.StepReframe, true
	default:
		return "", false
	}
}

func decodeResult[T any](msg *envelope.Message) (T, error) {
	var zero T
	var rp envelope.ResultPayload
	if err := json.Unmarshal(msg.Payload, &rp); err != nil {
		return zero, err
	}
	if len(rp.Output) == 0 {
		return zero, nil
	}
	var out T
	if err := json.Unmarshal(rp.Output, &out); err != nil {
		return zero, err
	}
	return out, nil
}
