package media

import (
	"context"

	"go-api/internal/application/apperr"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

// ErrMediaNotReady is returned when a mutation requires ready/rendering status.
var ErrMediaNotReady = apperr.Conflict("media is not ready")

// ErrMediaNotEditable is returned when timeline/config edits require status=ready.
var ErrMediaNotEditable = apperr.Conflict("media is not editable")

// stepDone reports whether a step is finished for the ready gate.
func stepDone(status domainmedia.StepStatus) bool {
	return status == domainmedia.StepStatusCompleted ||
		status == domainmedia.StepStatusSkipped ||
		status == domainmedia.StepStatusCancelled
}

// TextDetectionEnabled is true when any transcript-based cut detector is on.
func TextDetectionEnabled(cfg *domainmedia.Configuration) bool {
	if cfg == nil {
		return false
	}
	return cfg.FillersEnabled || cfg.RepetitionsEnabled || cfg.FalseStartsEnabled
}

// requiredStepsForReady lists pipeline steps that must finish before media becomes editable.
// Excludes render / reframe / scenes (on-demand). Text is only required when enabled in config.
func requiredStepsForReady(m *domainmedia.MediaFile, textEnabled bool) []domainmedia.StepKind {
	required := []domainmedia.StepKind{
		domainmedia.StepProbe,
		domainmedia.StepProxy,
	}
	hasAudio := m.HasAudio != nil && *m.HasAudio
	if hasAudio {
		required = append(required,
			domainmedia.StepAudio,
			domainmedia.StepWaveform,
			domainmedia.StepSilence,
			domainmedia.StepTranscribe,
		)
		if textEnabled {
			required = append(required, domainmedia.StepText)
		}
		required = append(required, domainmedia.StepLLM)
	}
	return required
}

// TryMarkMediaReady sets status=ready when all required (non-render) steps are done.
// Only transitions from processing → ready. Ignores uploading/fetching/rendering/failed/ready.
func TryMarkMediaReady(ctx context.Context, tx port.TxManager, clk port.Clock, repo domainmedia.WriteRepository, outbox port.OutboxRepository, mediaID uuid.UUID) error {
	return tryMarkMediaReady(ctx, tx, clk, repo, outbox, mediaID)
}

func tryMarkMediaReady(ctx context.Context, tx port.TxManager, clk port.Clock, repo domainmedia.WriteRepository, outbox port.OutboxRepository, mediaID uuid.UUID) error {
	m, err := repo.GetByID(ctx, mediaID)
	if err != nil || m == nil {
		return err
	}
	if m.Status != domainmedia.StatusProcessing {
		return nil
	}

	cfg, err := repo.GetConfiguration(ctx, mediaID)
	if err != nil {
		return err
	}

	for _, kind := range requiredStepsForReady(m, TextDetectionEnabled(cfg)) {
		step, err := repo.GetStep(ctx, mediaID, kind)
		if err != nil {
			return err
		}
		if step == nil || !stepDone(step.Status) {
			return nil
		}
	}

	if err := m.MarkReady(clk); err != nil {
		return err
	}
	return tx.WithinTx(ctx, func(txCtx context.Context) error {
		// Render is on-demand but the step row must always exist for the Steps UI.
		if err := EnsurePendingStep(txCtx, clk, repo, mediaID, domainmedia.StepRender); err != nil {
			return err
		}
		if err := repo.Update(txCtx, m); err != nil {
			return err
		}
		if outbox == nil {
			return nil
		}
		return outbox.StoreEvents(txCtx, m.PullEvents())
	})
}

// MarkMediaProcessing moves ready/rendering media back to processing (reanalyze).
func MarkMediaProcessing(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID) error {
	m, err := repo.GetByID(ctx, mediaID)
	if err != nil || m == nil {
		return err
	}
	if m.Status != domainmedia.StatusReady && m.Status != domainmedia.StatusRendering {
		return nil
	}
	if err := m.MarkProcessing(clk); err != nil {
		return err
	}
	return repo.Update(ctx, m)
}

// MarkMediaRendering sets media to rendering when an encode is enqueued.
func MarkMediaRendering(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID) error {
	m, err := repo.GetByID(ctx, mediaID)
	if err != nil || m == nil {
		return err
	}
	if m.Status == domainmedia.StatusRendering {
		return nil
	}
	if m.Status != domainmedia.StatusReady {
		return ErrMediaNotReady
	}
	if err := m.MarkRendering(clk); err != nil {
		return err
	}
	return repo.Update(ctx, m)
}

// ReturnMediaToReadyIfIdle sets ready when no in-flight renders remain.
func ReturnMediaToReadyIfIdle(
	ctx context.Context,
	clk port.Clock,
	mediaRepo domainmedia.WriteRepository,
	inFlight func(context.Context, uuid.UUID) (bool, error),
	mediaID uuid.UUID,
) error {
	if mediaID == uuid.Nil || mediaRepo == nil || inFlight == nil {
		return nil
	}
	busy, err := inFlight(ctx, mediaID)
	if err != nil || busy {
		return err
	}
	m, err := mediaRepo.GetByID(ctx, mediaID)
	if err != nil || m == nil {
		return err
	}
	if m.Status != domainmedia.StatusRendering {
		return nil
	}
	if err := m.ReturnToReady(clk); err != nil {
		return err
	}
	return mediaRepo.Update(ctx, m)
}
