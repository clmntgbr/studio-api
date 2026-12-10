package media

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/fixtures/txfake"
	appclock "go-api/internal/infrastructure/clock"

	"github.com/google/uuid"
)

var testClk = appclock.FixedClock{T: time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)}

type fakeReadyMediaRepo struct {
	media   *domainmedia.MediaFile
	cfg     *domainmedia.Configuration
	steps   map[domainmedia.StepKind]*domainmedia.ProcessingStep
	updated *domainmedia.MediaFile
}

func (f *fakeReadyMediaRepo) Save(context.Context, *domainmedia.MediaFile) error { panic("unused") }
func (f *fakeReadyMediaRepo) Update(_ context.Context, m *domainmedia.MediaFile) error {
	cp := *m
	f.updated = &cp
	f.media = &cp
	return nil
}
func (f *fakeReadyMediaRepo) UpdateFromStatuses(context.Context, *domainmedia.MediaFile, []domainmedia.Status) (bool, error) {
	panic("unused")
}
func (f *fakeReadyMediaRepo) GetByID(context.Context, uuid.UUID) (*domainmedia.MediaFile, error) {
	return f.media, nil
}
func (f *fakeReadyMediaRepo) GetByIDForOwner(ctx context.Context, id, _ uuid.UUID) (*domainmedia.MediaFile, error) {
	return f.GetByID(ctx, id)
}
func (f *fakeReadyMediaRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*domainmedia.MediaFile, error) {
	return f.GetByID(ctx, id)
}
func (f *fakeReadyMediaRepo) Delete(context.Context, uuid.UUID) error { panic("unused") }
func (f *fakeReadyMediaRepo) SaveAsset(context.Context, *domainmedia.Asset) error {
	panic("unused")
}
func (f *fakeReadyMediaRepo) SaveConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (f *fakeReadyMediaRepo) GetConfiguration(_ context.Context, id uuid.UUID) (*domainmedia.Configuration, error) {
	if f.cfg != nil {
		return f.cfg, nil
	}
	return domainmedia.DefaultConfiguration(testClk, id), nil
}
func (f *fakeReadyMediaRepo) UpdateConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (f *fakeReadyMediaRepo) GetAssetByKind(context.Context, uuid.UUID, string) (*domainmedia.Asset, error) {
	panic("unused")
}
func (f *fakeReadyMediaRepo) SaveStep(_ context.Context, step *domainmedia.ProcessingStep) error {
	if f.steps == nil {
		f.steps = map[domainmedia.StepKind]*domainmedia.ProcessingStep{}
	}
	cp := *step
	f.steps[step.Kind] = &cp
	return nil
}
func (f *fakeReadyMediaRepo) UpdateStep(context.Context, *domainmedia.ProcessingStep) error {
	panic("unused")
}
func (f *fakeReadyMediaRepo) GetStep(_ context.Context, _ uuid.UUID, kind domainmedia.StepKind) (*domainmedia.ProcessingStep, error) {
	return f.steps[kind], nil
}
func (f *fakeReadyMediaRepo) SaveStepRun(context.Context, *domainmedia.ProcessingStepRun) error {
	panic("unused")
}

func TestRequiredStepsForReady_WithAudio_TextEnabled(t *testing.T) {
	has := true
	m := &domainmedia.MediaFile{HasAudio: &has}
	got := requiredStepsForReady(m, true)
	want := []domainmedia.StepKind{
		domainmedia.StepProbe,
		domainmedia.StepProxy,
		domainmedia.StepAudio,
		domainmedia.StepWaveform,
		domainmedia.StepSilence,
		domainmedia.StepTranscribe,
		domainmedia.StepText,
		domainmedia.StepLLM,
	}
	if len(got) != len(want) {
		t.Fatalf("len=%d want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%s want %s", i, got[i], want[i])
		}
	}
}

func TestRequiredStepsForReady_WithAudio_TextDisabled(t *testing.T) {
	has := true
	m := &domainmedia.MediaFile{HasAudio: &has}
	got := requiredStepsForReady(m, false)
	for _, k := range got {
		if k == domainmedia.StepText {
			t.Fatal("text must not be required when disabled")
		}
	}
	if len(got) != 7 {
		t.Fatalf("len=%d want 7: %v", len(got), got)
	}
}

func TestRequiredStepsForReady_NoAudio(t *testing.T) {
	has := false
	m := &domainmedia.MediaFile{HasAudio: &has}
	got := requiredStepsForReady(m, true)
	if len(got) != 2 || got[0] != domainmedia.StepProbe || got[1] != domainmedia.StepProxy {
		t.Fatalf("got=%v", got)
	}
}

func TestTryMarkMediaReady_ReadyWithoutTextWhenDisabled(t *testing.T) {
	has := true
	id := uuid.New()
	cfg := domainmedia.DefaultConfiguration(testClk, id)
	cfg.FillersEnabled = false
	cfg.RepetitionsEnabled = false
	cfg.FalseStartsEnabled = false
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusProcessing, HasAudio: &has},
		cfg:   cfg,
		steps: map[domainmedia.StepKind]*domainmedia.ProcessingStep{},
	}
	for _, k := range requiredStepsForReady(repo.media, false) {
		repo.steps[k] = &domainmedia.ProcessingStep{Kind: k, Status: domainmedia.StepStatusCompleted}
	}
	if err := tryMarkMediaReady(context.Background(), txfake.Passthrough{}, testClk, repo, nil, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusReady {
		t.Fatalf("status=%s want ready", repo.media.Status)
	}
	if _, ok := repo.steps[domainmedia.StepRender]; ok {
		t.Fatal("render step must not be created until Ship/Render")
	}
}

func TestTryMarkMediaReady_WaitsForLLM(t *testing.T) {
	has := true
	id := uuid.New()
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusProcessing, HasAudio: &has},
		cfg:   domainmedia.DefaultConfiguration(testClk, id),
		steps: map[domainmedia.StepKind]*domainmedia.ProcessingStep{},
	}
	for _, k := range requiredStepsForReady(repo.media, true) {
		if k == domainmedia.StepLLM {
			continue
		}
		repo.steps[k] = &domainmedia.ProcessingStep{Kind: k, Status: domainmedia.StepStatusCompleted}
	}
	if err := tryMarkMediaReady(context.Background(), txfake.Passthrough{}, testClk, repo, nil, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusProcessing {
		t.Fatalf("status=%s want processing", repo.media.Status)
	}

	repo.steps[domainmedia.StepLLM] = &domainmedia.ProcessingStep{
		Kind: domainmedia.StepLLM, Status: domainmedia.StepStatusCompleted,
	}
	if err := tryMarkMediaReady(context.Background(), txfake.Passthrough{}, testClk, repo, nil, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusReady {
		t.Fatalf("status=%s want ready", repo.media.Status)
	}
}

func TestTryMarkMediaReady_IgnoresRendering(t *testing.T) {
	id := uuid.New()
	has := false
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusRendering, HasAudio: &has},
		steps: map[domainmedia.StepKind]*domainmedia.ProcessingStep{
			domainmedia.StepProbe: {Status: domainmedia.StepStatusCompleted},
			domainmedia.StepProxy: {Status: domainmedia.StepStatusCompleted},
		},
	}
	if err := tryMarkMediaReady(context.Background(), txfake.Passthrough{}, testClk, repo, nil, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusRendering {
		t.Fatalf("status=%s", repo.media.Status)
	}
}

func TestMarkMediaRendering_FromReady(t *testing.T) {
	id := uuid.New()
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusReady},
	}
	if err := MarkMediaRendering(context.Background(), testClk, repo, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusRendering {
		t.Fatalf("status=%s", repo.media.Status)
	}
}

func TestMarkMediaRendering_FromProcessing(t *testing.T) {
	id := uuid.New()
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusProcessing},
	}
	if err := MarkMediaRendering(context.Background(), testClk, repo, id); !errors.Is(err, ErrMediaNotReady) {
		t.Fatalf("err=%v", err)
	}
}

func TestReturnMediaToReadyIfIdle(t *testing.T) {
	id := uuid.New()
	repo := &fakeReadyMediaRepo{
		media: &domainmedia.MediaFile{ID: id, Status: domainmedia.StatusRendering},
	}
	if err := ReturnMediaToReadyIfIdle(context.Background(), testClk, repo, func(context.Context, uuid.UUID) (bool, error) {
		return false, nil
	}, id); err != nil {
		t.Fatal(err)
	}
	if repo.media.Status != domainmedia.StatusReady {
		t.Fatalf("status=%s", repo.media.Status)
	}
}
