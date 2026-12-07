package timelinetest

import (
	"context"
	"time"

	timelinecmd "go-api/internal/application/command/timeline"
	timelinequery "go-api/internal/application/query/timeline"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type mockPreview struct {
	calls int
	cmd   timelinecmd.PreviewCommand
	out   *timelinecmd.PreviewResult
	err   error
}

func (m *mockPreview) Handle(_ context.Context, cmd timelinecmd.PreviewCommand) (*timelinecmd.PreviewResult, error) {
	m.calls++
	m.cmd = cmd
	return m.out, m.err
}

type mockValidate struct {
	calls int
	cmd   timelinecmd.ValidateCommand
	out   *domaintimeline.Timeline
	err   error
}

func (m *mockValidate) Handle(_ context.Context, cmd timelinecmd.ValidateCommand) (*domaintimeline.Timeline, error) {
	m.calls++
	m.cmd = cmd
	return m.out, m.err
}

type mockGet struct {
	calls int
	view  *timelinequery.TimelineView
	err   error
}

func (m *mockGet) Handle(_ context.Context, _ timelinequery.GetTimelineQuery) (*timelinequery.TimelineView, error) {
	m.calls++
	return m.view, m.err
}

type mockListVersions struct {
	calls int
	items []domaintimeline.Timeline
	err   error
}

func (m *mockListVersions) Handle(_ context.Context, _ timelinequery.ListVersionsQuery) ([]domaintimeline.Timeline, error) {
	m.calls++
	return m.items, m.err
}

type mockGetSubtitles struct {
	calls       int
	last        timelinequery.GetSubtitlesQuery
	body        string
	contentType string
	err         error
}

func (m *mockGetSubtitles) Handle(_ context.Context, q timelinequery.GetSubtitlesQuery) (string, string, error) {
	m.calls++
	m.last = q
	ct := m.contentType
	if ct == "" {
		ct = "text/x-ssa"
	}
	return m.body, ct, m.err
}

type mockGetExport struct {
	calls    int
	last     timelinequery.GetExportQuery
	body     string
	ctype    string
	filename string
	err      error
}

func (m *mockGetExport) Handle(_ context.Context, q timelinequery.GetExportQuery) (string, string, string, error) {
	m.calls++
	m.last = q
	ct := m.ctype
	if ct == "" {
		ct = "application/xml"
	}
	fn := m.filename
	if fn == "" {
		fn = "timeline." + q.Format
	}
	return m.body, ct, fn, m.err
}

func sampleTimeline() *domaintimeline.Timeline {
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	return &domaintimeline.Timeline{
		ID:          testutil.TestTimelineID,
		MediaFileID: testutil.TestMediaID,
		Version:     1,
		Status:      domaintimeline.StatusDraft,
		Fingerprint: "fp-1",
		DurationMs:  10000,
		CreatedAt:   now,
	}
}

func sampleView() *timelinequery.TimelineView {
	t := sampleTimeline()
	return &timelinequery.TimelineView{
		Timeline: t,
		Segments: []domaintimeline.Segment{{
			ID:            uuid.New(),
			TimelineID:    t.ID,
			SegmentIndex:  0,
			MediaFileID:   testutil.TestMediaID,
			SourceStartMs: 0,
			SourceEndMs:   10000,
			OutputStartMs: 0,
			OutputEndMs:   10000,
		}},
		Decisions: nil,
	}
}

func samplePreview() *timelinecmd.PreviewResult {
	return &timelinecmd.PreviewResult{
		Output: engine.Output{
			Fingerprint: "preview-fp",
			DurationMs:  9000,
			Segments: []engine.Segment{{
				SegmentIndex:  0,
				MediaFileID:   testutil.TestMediaID,
				SourceStartMs: 0,
				SourceEndMs:   9000,
				OutputStartMs: 0,
				OutputEndMs:   9000,
			}},
		},
	}
}

func newHandler(preview *mockPreview, validate *mockValidate, get *mockGet) *handler.TimelineHandler {
	return newHandlerFull(preview, validate, get, nil, nil, nil)
}

func newHandlerFull(
	preview *mockPreview,
	validate *mockValidate,
	get *mockGet,
	list *mockListVersions,
	subs *mockGetSubtitles,
	exp *mockGetExport,
) *handler.TimelineHandler {
	if preview == nil {
		preview = &mockPreview{}
	}
	if validate == nil {
		validate = &mockValidate{}
	}
	if get == nil {
		get = &mockGet{}
	}
	if list == nil {
		list = &mockListVersions{}
	}
	if subs == nil {
		subs = &mockGetSubtitles{}
	}
	if exp == nil {
		exp = &mockGetExport{}
	}
	return handler.NewTimelineHandler(preview, validate, get, list, subs, exp)
}

func mount(h *handler.TimelineHandler, withUser bool) *fiber.App {
	app := testutil.NewTestApp()
	auth := testutil.WithUserWithoutProject(testutil.TestUserID)
	if withUser {
		app.Get("/api/media/:id/timeline", auth, h.Get)
		app.Get("/api/media/:id/timeline/versions", auth, h.ListVersions)
		app.Get("/api/media/:id/timeline/subtitles.ass", auth, h.GetSubtitlesASS)
		app.Get("/api/media/:id/timeline/subtitles.srt", auth, h.GetSubtitlesSRT)
		app.Get("/api/media/:id/timeline/export.fcpxml", auth, h.GetExportFCPXML)
		app.Get("/api/media/:id/timeline/export.edl", auth, h.GetExportEDL)
		app.Get("/api/media/:id/timeline/export.otio", auth, h.GetExportOTIO)
		app.Get("/api/media/:id/timeline/export.premiere.xml", auth, h.GetExportPremiere)
		app.Post("/api/media/:id/timeline/preview", auth, h.Preview)
		app.Post("/api/media/:id/timeline/validate", auth, h.Validate)
		return app
	}
	app.Get("/api/media/:id/timeline", h.Get)
	app.Get("/api/media/:id/timeline/versions", h.ListVersions)
	app.Get("/api/media/:id/timeline/subtitles.ass", h.GetSubtitlesASS)
	app.Get("/api/media/:id/timeline/subtitles.srt", h.GetSubtitlesSRT)
	app.Get("/api/media/:id/timeline/export.fcpxml", h.GetExportFCPXML)
	app.Get("/api/media/:id/timeline/export.edl", h.GetExportEDL)
	app.Get("/api/media/:id/timeline/export.otio", h.GetExportOTIO)
	app.Get("/api/media/:id/timeline/export.premiere.xml", h.GetExportPremiere)
	app.Post("/api/media/:id/timeline/preview", h.Preview)
	app.Post("/api/media/:id/timeline/validate", h.Validate)
	return app
}
