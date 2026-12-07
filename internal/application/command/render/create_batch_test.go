package render

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	domainclip "go-api/internal/domain/clip"
	domainoutputpreset "go-api/internal/domain/outputpreset"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"
	domaintimeline "go-api/internal/domain/timeline"
	appclock "go-api/internal/infrastructure/clock"

	"github.com/google/uuid"
)

type fakeClipRead struct {
	byID map[uuid.UUID]*domainclip.Clip
}

func (f *fakeClipRead) ListByMedia(context.Context, uuid.UUID) ([]domainclip.Clip, error) {
	panic("unused")
}
func (f *fakeClipRead) FindByID(_ context.Context, id uuid.UUID) (*domainclip.Clip, error) {
	if f.byID == nil {
		return nil, nil
	}
	return f.byID[id], nil
}

type batchRenderRepo struct {
	saved   []*domainrender.Render
	batches []*domainrender.Batch
}

func (f *batchRenderRepo) WithTransaction(context.Context, func(context.Context) error) error {
	panic("unused")
}
func (f *batchRenderRepo) SaveBatch(_ context.Context, b *domainrender.Batch) error {
	cp := *b
	f.batches = append(f.batches, &cp)
	return nil
}
func (f *batchRenderRepo) UpdateBatch(context.Context, *domainrender.Batch) error { return nil }
func (f *batchRenderRepo) GetBatchByID(context.Context, uuid.UUID) (*domainrender.Batch, error) {
	panic("unused")
}
func (f *batchRenderRepo) ListOutputsByBatch(_ context.Context, batchID uuid.UUID) ([]domainrender.Render, error) {
	out := make([]domainrender.Render, 0, len(f.saved))
	for _, r := range f.saved {
		if r.BatchID == batchID {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *batchRenderRepo) Save(_ context.Context, r *domainrender.Render) error {
	cp := *r
	f.saved = append(f.saved, &cp)
	return nil
}
func (f *batchRenderRepo) Update(_ context.Context, r *domainrender.Render) error {
	for i := range f.saved {
		if f.saved[i].ID == r.ID {
			cp := *r
			f.saved[i] = &cp
			return nil
		}
	}
	cp := *r
	f.saved = append(f.saved, &cp)
	return nil
}
func (f *batchRenderRepo) GetByID(context.Context, uuid.UUID) (*domainrender.Render, error) {
	panic("unused")
}
func (f *batchRenderRepo) FindByFingerprint(context.Context, uuid.UUID, string) (*domainrender.Render, error) {
	return nil, nil
}
func (f *batchRenderRepo) HasInFlightByMedia(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (f *batchRenderRepo) HasInFlightByBatch(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

type failingRenderJobs struct {
	failClip uuid.UUID
	calls    int
}

func (f *failingRenderJobs) PublishFetchJob(context.Context, string, string) error { panic("unused") }
func (f *failingRenderJobs) PublishProbeJob(context.Context, string, string) error { panic("unused") }
func (f *failingRenderJobs) PublishAudioJob(context.Context, string, string) error { panic("unused") }
func (f *failingRenderJobs) PublishProxyJob(context.Context, string, string) error { panic("unused") }
func (f *failingRenderJobs) PublishWaveformJob(context.Context, string, string) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishSilenceJob(context.Context, string, string, port.SilenceJobOptions) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishTranscribeJob(context.Context, string, string, port.TranscribeJobOptions) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishTextJob(context.Context, string, string, port.TextJobOptions) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishLLMJob(context.Context, string, string, port.LLMJobOptions) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishScenesJob(context.Context, string, string, int) error {
	panic("unused")
}
func (f *failingRenderJobs) PublishRenderJob(_ context.Context, _ string, _ json.RawMessage) error {
	f.calls++
	if f.failClip != uuid.Nil {
		return errors.New("enqueue failed")
	}
	return nil
}
func (f *failingRenderJobs) PublishReframeJob(context.Context, string, string, int, int) error {
	panic("unused")
}

func newBatchCreateHarness(t *testing.T, mediaID, presetID uuid.UUID, clips *fakeClipRead, jobs port.JobPublisher) *CreateBatchHandler {
	t.Helper()
	timelineID := uuid.New()
	renders := &batchRenderRepo{}
	timelines := &fakeTimelineRead{
		head:     &domaintimeline.Timeline{ID: timelineID},
		segments: []domaintimeline.Segment{{MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 5000}},
	}
	presets := &fakePresetRepo{
		preset: &domainoutputpreset.Preset{ID: presetID, Width: 1080, Height: 1920, VideoCodec: "h264", AudioCodec: "aac"},
	}
	media := &fakeMediaWrite{mediaID: mediaID, source: "sources/vid.mp4", proxyKey: "proxies/vid.mp4"}
	create := NewCreateHandler(renders, timelines, presets, media, clips, jobs, nil, nil, "", appclock.RealClock{})
	return NewCreateBatchHandler(create)
}

func TestCreateBatch_RejectsTooManyClipIDs(t *testing.T) {
	h := NewCreateBatchHandler(NewCreateHandler(nil, nil, nil, nil, nil, nil, nil, nil, "", appclock.RealClock{}))
	clipIDs := make([]uuid.UUID, domainrender.MaxBatchClips+1)
	for i := range clipIDs {
		clipIDs[i] = uuid.New()
	}
	_, err := h.Handle(context.Background(), CreateBatchCommand{
		MediaID:  uuid.New(),
		PresetID: uuid.New(),
		ClipIDs:  clipIDs,
	})
	if err == nil || !strings.Contains(err.Error(), "50") {
		t.Fatalf("err=%v", err)
	}
}

func TestCreateBatch_FailedClipIDs_WrongMedia(t *testing.T) {
	mediaID := uuid.New()
	presetID := uuid.New()
	goodClip := uuid.New()
	badClip := uuid.New()
	clips := &fakeClipRead{
		byID: map[uuid.UUID]*domainclip.Clip{
			goodClip: {ID: goodClip, MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 1000},
			badClip:  {ID: badClip, MediaFileID: uuid.New(), SourceStartMs: 0, SourceEndMs: 1000},
		},
	}
	jobs := &fakeJobs{}
	h := newBatchCreateHarness(t, mediaID, presetID, clips, jobs)

	batch, err := h.Handle(context.Background(), CreateBatchCommand{
		MediaID:  mediaID,
		PresetID: presetID,
		ClipIDs:  []uuid.UUID{goodClip, badClip},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(batch.FailedClipIDs) != 1 || batch.FailedClipIDs[0] != badClip {
		t.Fatalf("failedClipIDs=%v want [%s]", batch.FailedClipIDs, badClip)
	}
	if len(batch.Outputs) != 1 {
		t.Fatalf("outputs=%d want 1", len(batch.Outputs))
	}
}

func TestCreateBatch_FailedClipIDs_EnqueueError(t *testing.T) {
	mediaID := uuid.New()
	presetID := uuid.New()
	clipID := uuid.New()
	clips := &fakeClipRead{
		byID: map[uuid.UUID]*domainclip.Clip{
			clipID: {ID: clipID, MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 1000},
		},
	}
	jobs := &failingRenderJobs{failClip: clipID}
	h := newBatchCreateHarness(t, mediaID, presetID, clips, jobs)

	_, err := h.Handle(context.Background(), CreateBatchCommand{
		MediaID:  mediaID,
		PresetID: presetID,
		ClipIDs:  []uuid.UUID{clipID},
	})
	if err == nil {
		t.Fatal("expected error when every clip fails")
	}
	if !strings.Contains(err.Error(), "failed to enqueue any encode") {
		t.Fatalf("err=%v", err)
	}
}

func TestCreateBatch_FailedClipIDs_PartialEnqueueError(t *testing.T) {
	mediaID := uuid.New()
	presetID := uuid.New()
	firstClip := uuid.New()
	secondClip := uuid.New()
	clips := &fakeClipRead{
		byID: map[uuid.UUID]*domainclip.Clip{
			firstClip:  {ID: firstClip, MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 1000},
			secondClip: {ID: secondClip, MediaFileID: mediaID, SourceStartMs: 1000, SourceEndMs: 2000},
		},
	}
	jobs := &failOnNthRenderJobs{failOn: 2}
	h := newBatchCreateHarness(t, mediaID, presetID, clips, jobs)

	batch, err := h.Handle(context.Background(), CreateBatchCommand{
		MediaID:  mediaID,
		PresetID: presetID,
		ClipIDs:  []uuid.UUID{firstClip, secondClip},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(batch.FailedClipIDs) != 1 || batch.FailedClipIDs[0] != secondClip {
		t.Fatalf("failedClipIDs=%v want [%s]", batch.FailedClipIDs, secondClip)
	}
	if len(batch.Outputs) != 1 {
		t.Fatalf("outputs=%d", len(batch.Outputs))
	}
}

type failOnNthRenderJobs struct {
	n      int
	failOn int
}

func (p *failOnNthRenderJobs) PublishFetchJob(context.Context, string, string) error { panic("unused") }
func (p *failOnNthRenderJobs) PublishProbeJob(context.Context, string, string) error { panic("unused") }
func (p *failOnNthRenderJobs) PublishAudioJob(context.Context, string, string) error { panic("unused") }
func (p *failOnNthRenderJobs) PublishProxyJob(context.Context, string, string) error { panic("unused") }
func (p *failOnNthRenderJobs) PublishWaveformJob(context.Context, string, string) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishSilenceJob(context.Context, string, string, port.SilenceJobOptions) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishTranscribeJob(context.Context, string, string, port.TranscribeJobOptions) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishTextJob(context.Context, string, string, port.TextJobOptions) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishLLMJob(context.Context, string, string, port.LLMJobOptions) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishScenesJob(context.Context, string, string, int) error {
	panic("unused")
}
func (p *failOnNthRenderJobs) PublishRenderJob(context.Context, string, json.RawMessage) error {
	p.n++
	if p.n >= p.failOn {
		return errors.New("enqueue failed")
	}
	return nil
}
func (p *failOnNthRenderJobs) PublishReframeJob(context.Context, string, string, int, int) error {
	panic("unused")
}
