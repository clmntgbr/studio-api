package media

import (
	"context"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

// CompleteStep marks a processing step completed and appends a timing run.
func CompleteStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	return completeStep(ctx, clk, repo, mediaID, kind, at)
}

func completeStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	created := false
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		created = true
	}
	if !created && step.Status == domainmedia.StepStatusCompleted {
		return nil
	}

	started := stepStartAt(step, at)
	step.StartedAt = &started
	step.Status = domainmedia.StepStatusCompleted
	step.Progress = 1
	completed := at
	step.CompletedAt = &completed
	if step.Attempt < 1 {
		step.Attempt = 1
	}

	run := domainmedia.NewProcessingStepRun(clk, mediaID, kind, step.Attempt, started, at, domainmedia.StepStatusCompleted, nil)

	if created {
		if err := repo.SaveStep(ctx, step); err != nil {
			return err
		}
	} else {
		if err := repo.UpdateStep(ctx, step); err != nil {
			return err
		}
	}
	return repo.SaveStepRun(ctx, run)
}

// MarkStepRunning sets a step to running (first progress tick). Idempotent for completed steps.
// Optional progress (0–100 or 0–1) is stored normalized to 0–1 when higher than current.
func MarkStepRunning(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	return markStepRunning(ctx, clk, repo, mediaID, kind, at, nil)
}

func MarkStepRunningProgress(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time, pct float64) error {
	return markStepRunning(ctx, clk, repo, mediaID, kind, at, &pct)
}

func markStepRunning(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time, pct *float64) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		step.Status = domainmedia.StepStatusRunning
		step.QueuedAt = &at
		step.StartedAt = &at
		if pct != nil {
			step.Progress = normalizeStepProgress(*pct)
		}
		return repo.SaveStep(ctx, step)
	}
	if step.Status == domainmedia.StepStatusCompleted ||
		step.Status == domainmedia.StepStatusFailed ||
		step.Status == domainmedia.StepStatusCancelled {
		return nil
	}
	changed := false
	if step.Status != domainmedia.StepStatusRunning {
		step.Status = domainmedia.StepStatusRunning
		changed = true
	}
	if step.StartedAt == nil {
		step.StartedAt = &at
		changed = true
	}
	if pct != nil {
		p := normalizeStepProgress(*pct)
		if p > step.Progress {
			step.Progress = p
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return repo.UpdateStep(ctx, step)
}

func normalizeStepProgress(pct float64) float64 {
	if pct > 1 {
		pct /= 100
	}
	if pct < 0 {
		return 0
	}
	if pct > 1 {
		return 1
	}
	return pct
}

// FailStep marks a processing step as failed and records a timing run.
func FailStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time, errMsg string) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	created := false
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		created = true
	}
	if !created && (step.Status == domainmedia.StepStatusCompleted || step.Status == domainmedia.StepStatusFailed) {
		return nil
	}
	started := stepStartAt(step, at)
	step.StartedAt = &started
	step.Status = domainmedia.StepStatusFailed
	msg := errMsg
	if msg == "" {
		msg = "step failed"
	}
	step.ErrorMessage = &msg
	completed := at
	step.CompletedAt = &completed
	if step.Attempt < 1 {
		step.Attempt = 1
	}
	run := domainmedia.NewProcessingStepRun(clk, mediaID, kind, step.Attempt, started, at, domainmedia.StepStatusFailed, &msg)
	if created {
		if err := repo.SaveStep(ctx, step); err != nil {
			return err
		}
	} else if err := repo.UpdateStep(ctx, step); err != nil {
		return err
	}
	return repo.SaveStepRun(ctx, run)
}

// stepStartAt picks a started timestamp that is never after `at` (DB check: completed_at >= started_at).
// Do not use CreatedAt: NewProcessingStep stamps CreatedAt from the injected clock, which can be after a captured `at`.
func stepStartAt(step *domainmedia.ProcessingStep, at time.Time) time.Time {
	started := at
	if step.StartedAt != nil {
		started = *step.StartedAt
	} else if step.QueuedAt != nil {
		started = *step.QueuedAt
	}
	if started.After(at) {
		return at
	}
	return started
}

// SkipStep marks a processing step as skipped (optional work that will not run).
func SkipStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		step.Status = domainmedia.StepStatusSkipped
		step.Attempt = 1
		step.Progress = 1
		done := at
		step.CompletedAt = &done
		q := at
		step.QueuedAt = &q
		return repo.SaveStep(ctx, step)
	}
	if step.Status == domainmedia.StepStatusCompleted ||
		step.Status == domainmedia.StepStatusSkipped ||
		step.Status == domainmedia.StepStatusCancelled {
		return nil
	}
	step.Status = domainmedia.StepStatusSkipped
	step.Progress = 1
	step.ErrorMessage = nil
	done := at
	step.CompletedAt = &done
	return repo.UpdateStep(ctx, step)
}

// EnsurePendingStep creates a step row in pending if missing (placeholder until work starts).
// Never changes an existing row — safe to call on every media create / ready transition.
func EnsurePendingStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step != nil {
		return nil
	}
	return repo.SaveStep(ctx, domainmedia.NewProcessingStep(clk, mediaID, kind))
}

// QueueStep marks a processing step as queued.
func QueueStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	return queueStep(ctx, clk, repo, mediaID, kind, at)
}

func queueStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		step.Status = domainmedia.StepStatusQueued
		step.Attempt = 1 // align with studiojobs NewJob(..., attempt=1)
		q := at
		step.QueuedAt = &q
		return repo.SaveStep(ctx, step)
	}
	if step.Status == domainmedia.StepStatusCompleted ||
		step.Status == domainmedia.StepStatusQueued ||
		step.Status == domainmedia.StepStatusRunning {
		return nil
	}
	step.Status = domainmedia.StepStatusQueued
	if step.Attempt < 1 {
		step.Attempt = 1
	}
	q := at
	step.QueuedAt = &q
	return repo.UpdateStep(ctx, step)
}

// EffectiveStepAttempt normalizes unset attempts to 1 (job publishers always send attempt≥1).
func EffectiveStepAttempt(attempt int) int {
	if attempt < 1 {
		return 1
	}
	return attempt
}

// RequeueStep resets a step to queued (render again / reanalyze). Always bumps attempt when the row exists.
func RequeueStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		step.Status = domainmedia.StepStatusQueued
		step.Attempt = 1
		q := at
		step.QueuedAt = &q
		return repo.SaveStep(ctx, step)
	}
	step.Status = domainmedia.StepStatusQueued
	step.Progress = 0
	step.ErrorMessage = nil
	step.StartedAt = nil
	step.CompletedAt = nil
	q := at
	step.QueuedAt = &q
	step.Attempt++
	if step.Attempt < 1 {
		step.Attempt = 1
	}
	return repo.UpdateStep(ctx, step)
}

// ActivateStep ensures work is marked active without demoting an in-flight step.
// queued/running → no-op; pending/completed/failed/… → queued (new attempt).
func ActivateStep(ctx context.Context, clk port.Clock, repo domainmedia.WriteRepository, mediaID uuid.UUID, kind domainmedia.StepKind, at time.Time) error {
	step, err := repo.GetStep(ctx, mediaID, kind)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(clk, mediaID, kind)
		step.Status = domainmedia.StepStatusQueued
		step.Attempt = 1
		q := at
		step.QueuedAt = &q
		return repo.SaveStep(ctx, step)
	}
	if step.Status == domainmedia.StepStatusQueued || step.Status == domainmedia.StepStatusRunning {
		return nil
	}
	step.Status = domainmedia.StepStatusQueued
	step.Progress = 0
	step.ErrorMessage = nil
	step.StartedAt = nil
	step.CompletedAt = nil
	q := at
	step.QueuedAt = &q
	step.Attempt++
	if step.Attempt < 1 {
		step.Attempt = 1
	}
	return repo.UpdateStep(ctx, step)
}
