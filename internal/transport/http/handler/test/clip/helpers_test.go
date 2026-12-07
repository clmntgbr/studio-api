package cliptest

import (
	"context"
	"encoding/json"
	"time"

	clipcmd "go-api/internal/application/command/clip"
	rendercmd "go-api/internal/application/command/render"
	clipquery "go-api/internal/application/query/clip"
	domainclip "go-api/internal/domain/clip"
	domainrender "go-api/internal/domain/render"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

var testClipID = uuid.MustParse("01960000-0000-7000-8000-0000000000c1")
var testPresetID = uuid.MustParse("01960000-0000-7000-8000-0000000000a2")

type mockList struct {
	items []domainclip.Clip
	err   error
}

func (m *mockList) Handle(_ context.Context, _ clipquery.ListQuery) ([]domainclip.Clip, error) {
	if m.items != nil || m.err != nil {
		return m.items, m.err
	}
	return []domainclip.Clip{*sampleClip()}, nil
}

type mockCreate struct {
	calls int
	err   error
}

func (m *mockCreate) Handle(_ context.Context, _ clipcmd.CreateCommand) (*domainclip.Clip, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	return sampleClip(), nil
}

type mockUpdate struct {
	calls int
	err   error
}

func (m *mockUpdate) Handle(_ context.Context, _ clipcmd.UpdateCommand) (*domainclip.Clip, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	c := sampleClip()
	c.Selected = true
	return c, nil
}

type mockAnalyze struct {
	calls int
	err   error
}

func (m *mockAnalyze) Handle(_ context.Context, _ clipcmd.AnalyzeCommand) error {
	m.calls++
	return m.err
}

type mockGet struct {
	out *domainclip.Clip
	err error
}

func (m *mockGet) Handle(_ context.Context, _ clipquery.GetQuery) (*domainclip.Clip, error) {
	if m.out != nil || m.err != nil {
		return m.out, m.err
	}
	return sampleClip(), nil
}

type mockRender struct {
	calls int
	last  rendercmd.CreateCommand
	err   error
}

func (m *mockRender) Handle(_ context.Context, cmd rendercmd.CreateCommand) (*domainrender.Render, error) {
	m.calls++
	m.last = cmd
	if m.err != nil {
		return nil, m.err
	}
	return &domainrender.Render{
		ID:             uuid.MustParse("01960000-0000-7000-8000-0000000000e1"),
		MediaFileID:    testutil.TestMediaID,
		TimelineID:     testutil.TestTimelineID,
		Kind:           domainrender.KindClip,
		Strategy:       domainrender.StrategyFullRender,
		ClipID:         cmd.ClipID,
		OutputPresetID: cmd.PresetID,
		Status:         domainrender.StatusQueued,
		Plan:           json.RawMessage(`{}`),
		CreatedAt:      time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC),
	}, nil
}

func sampleClip() *domainclip.Clip {
	score := 0.8
	hook := "hook"
	return &domainclip.Clip{
		ID:            testClipID,
		MediaFileID:   testutil.TestMediaID,
		SourceStartMs: 1000,
		SourceEndMs:   5000,
		Origin:        "llm",
		Score:         &score,
		Hook:          &hook,
		Hashtags:      []string{},
		Selected:      false,
		CreatedAt:     time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC),
	}
}

func mount(list *mockList, create *mockCreate, update *mockUpdate, analyze *mockAnalyze, get *mockGet, render *mockRender, withUser bool) *fiber.App {
	if list == nil {
		list = &mockList{}
	}
	if create == nil {
		create = &mockCreate{}
	}
	if update == nil {
		update = &mockUpdate{}
	}
	if analyze == nil {
		analyze = &mockAnalyze{}
	}
	if get == nil {
		get = &mockGet{}
	}
	if render == nil {
		render = &mockRender{}
	}
	h := handler.NewClipHandler(list, create, update, analyze, get, render)
	app := testutil.NewTestApp()
	auth := testutil.WithUserWithoutProject(testutil.TestUserID)
	if withUser {
		app.Get("/api/media/:id/clips", auth, h.ListByMedia)
		app.Get("/api/media/:id/clips/numbered-pack", auth, h.NumberedPack)
		app.Post("/api/media/:id/clips", auth, h.Create)
		app.Post("/api/media/:id/clips/analyze", auth, h.Analyze)
		app.Patch("/api/clips/:id", auth, h.Update)
		app.Post("/api/clips/:id/render", auth, h.Render)
		return app
	}
	app.Get("/api/media/:id/clips", h.ListByMedia)
	app.Get("/api/media/:id/clips/numbered-pack", h.NumberedPack)
	app.Post("/api/media/:id/clips", h.Create)
	app.Post("/api/media/:id/clips/analyze", h.Analyze)
	app.Patch("/api/clips/:id", h.Update)
	app.Post("/api/clips/:id/render", h.Render)
	return app
}
