package overridetest

import (
	"context"
	"time"

	overridecmd "go-api/internal/application/command/override"
	domaindetection "go-api/internal/domain/detection"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type mockCreate struct {
	calls int
	last  overridecmd.CreateCommand
	out   *domaindetection.Override
	err   error
}

func (m *mockCreate) Handle(_ context.Context, cmd overridecmd.CreateCommand) (*domaindetection.Override, error) {
	m.calls++
	m.last = cmd
	if m.out != nil || m.err != nil {
		return m.out, m.err
	}
	kind := (*domaindetection.Kind)(nil)
	if cmd.Kind != nil {
		k := domaindetection.Kind(*cmd.Kind)
		kind = &k
	}
	return &domaindetection.Override{
		ID:            testutil.TestOverrideID,
		MediaFileID:   cmd.MediaID,
		Kind:          kind,
		Action:        domaindetection.DecisionAction(cmd.Action),
		SourceStartMs: cmd.SourceStartMs,
		SourceEndMs:   cmd.SourceEndMs,
		CreatedAt:     time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC),
	}, nil
}

type mockDelete struct {
	calls int
	last  overridecmd.DeleteCommand
	err   error
}

func (m *mockDelete) Handle(_ context.Context, cmd overridecmd.DeleteCommand) error {
	m.calls++
	m.last = cmd
	return m.err
}

type mockList struct {
	calls int
	last  uuid.UUID
	out   []domaindetection.Override
	err   error
}

func (m *mockList) ListOverridesByMedia(_ context.Context, mediaFileID uuid.UUID) ([]domaindetection.Override, error) {
	m.calls++
	m.last = mediaFileID
	return m.out, m.err
}

func mount(create *mockCreate, del *mockDelete, withUser bool) *fiber.App {
	return mountWithList(create, del, nil, withUser)
}

func mountWithList(create *mockCreate, del *mockDelete, list *mockList, withUser bool) *fiber.App {
	if create == nil {
		create = &mockCreate{}
	}
	if del == nil {
		del = &mockDelete{}
	}
	if list == nil {
		list = &mockList{}
	}
	h := handler.NewOverrideHandler(create, del, list)
	app := testutil.NewTestApp()
	auth := testutil.WithUserWithoutProject(testutil.TestUserID)
	if withUser {
		app.Get("/api/media/:id/overrides", auth, h.ListByMedia)
		app.Post("/api/media/:id/overrides", auth, h.Create)
		app.Delete("/api/overrides/:id", auth, h.Delete)
		return app
	}
	app.Get("/api/media/:id/overrides", h.ListByMedia)
	app.Post("/api/media/:id/overrides", h.Create)
	app.Delete("/api/overrides/:id", h.Delete)
	return app
}

func validBody() map[string]any {
	return map[string]any{
		"action":        "keep",
		"sourceStartMs": 1000,
		"sourceEndMs":   2500,
		"kind":          "filler",
	}
}
