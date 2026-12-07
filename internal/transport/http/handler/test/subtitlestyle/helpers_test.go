package subtitlestyletest

import (
	"context"
	"encoding/json"
	"time"

	subtitlestylecmd "go-api/internal/application/command/subtitlestyle"
	subtitlestylequery "go-api/internal/application/query/subtitlestyle"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

var testStyleID = uuid.MustParse("01960000-0000-7000-8000-000000000006")

type mockCreate struct {
	calls int
	last  subtitlestylecmd.CreateCommand
	out   *domainsubtitlestyle.Style
	err   error
}

func (m *mockCreate) Handle(_ context.Context, cmd subtitlestylecmd.CreateCommand) (*domainsubtitlestyle.Style, error) {
	m.calls++
	m.last = cmd
	if m.out != nil || m.err != nil {
		return m.out, m.err
	}
	return sampleStyle(cmd.Name), nil
}

type mockUpdate struct {
	calls int
	last  subtitlestylecmd.UpdateCommand
	out   *domainsubtitlestyle.Style
	err   error
}

func (m *mockUpdate) Handle(_ context.Context, cmd subtitlestylecmd.UpdateCommand) (*domainsubtitlestyle.Style, error) {
	m.calls++
	m.last = cmd
	if m.out != nil || m.err != nil {
		return m.out, m.err
	}
	s := sampleStyle("updated")
	s.ID = cmd.ID
	return s, nil
}

type mockDelete struct {
	calls int
	last  subtitlestylecmd.DeleteCommand
	err   error
}

func (m *mockDelete) Handle(_ context.Context, cmd subtitlestylecmd.DeleteCommand) error {
	m.calls++
	m.last = cmd
	return m.err
}

type mockGet struct {
	calls int
	out   *domainsubtitlestyle.Style
	err   error
}

func (m *mockGet) Handle(_ context.Context, _ subtitlestylequery.GetQuery) (*domainsubtitlestyle.Style, error) {
	m.calls++
	if m.out != nil || m.err != nil {
		return m.out, m.err
	}
	return sampleStyle("default"), nil
}

type mockList struct {
	calls int
	items []domainsubtitlestyle.Style
	err   error
}

func (m *mockList) Handle(_ context.Context, _ subtitlestylequery.ListQuery) ([]domainsubtitlestyle.Style, error) {
	m.calls++
	if m.items != nil || m.err != nil {
		return m.items, m.err
	}
	return []domainsubtitlestyle.Style{*sampleStyle("default")}, nil
}

func sampleStyle(name string) *domainsubtitlestyle.Style {
	font := "Montserrat"
	size := 64
	base := "#FFFFFF"
	hi := "#FFE600"
	pos := "bottom"
	wpl := 3
	return &domainsubtitlestyle.Style{
		ID:             testStyleID,
		Name:           name,
		FontFamily:     &font,
		FontSize:       &size,
		BaseColor:      &base,
		HighlightColor: &hi,
		WordsPerLine:   &wpl,
		Position:       &pos,
		Uppercase:      true,
		Settings:       json.RawMessage(`{"animation":"pop"}`),
		CreatedAt:      time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC),
	}
}

func mount(create *mockCreate, update *mockUpdate, del *mockDelete, get *mockGet, list *mockList, withUser bool) *fiber.App {
	if create == nil {
		create = &mockCreate{}
	}
	if update == nil {
		update = &mockUpdate{}
	}
	if del == nil {
		del = &mockDelete{}
	}
	if get == nil {
		get = &mockGet{}
	}
	if list == nil {
		list = &mockList{}
	}
	h := handler.NewSubtitleStyleHandler(create, update, del, get, list)
	app := testutil.NewTestApp()
	auth := testutil.WithUserWithoutProject(testutil.TestUserID)
	if withUser {
		app.Get("/api/subtitle-styles", auth, h.List)
		app.Post("/api/subtitle-styles", auth, h.Create)
		app.Get("/api/subtitle-styles/:id", auth, h.GetByID)
		app.Patch("/api/subtitle-styles/:id", auth, h.Update)
		app.Delete("/api/subtitle-styles/:id", auth, h.Delete)
		return app
	}
	app.Get("/api/subtitle-styles", h.List)
	app.Post("/api/subtitle-styles", h.Create)
	app.Get("/api/subtitle-styles/:id", h.GetByID)
	app.Patch("/api/subtitle-styles/:id", h.Update)
	app.Delete("/api/subtitle-styles/:id", h.Delete)
	return app
}

func validCreateBody() map[string]any {
	return map[string]any{
		"name":           "Karaoke",
		"fontFamily":     "Montserrat",
		"fontSize":       64,
		"baseColor":      "#FFFFFF",
		"highlightColor": "#FFE600",
		"wordsPerLine":   3,
		"position":       "bottom",
		"uppercase":      true,
		"settings":       map[string]any{"animation": "pop"},
	}
}
