package llmartifacttest

import (
	"context"
	"encoding/json"
	"time"

	llmartifactquery "go-api/internal/application/query/llmartifact"
	domainllmartifact "go-api/internal/domain/llmartifact"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type mockArtifacts struct {
	items []domainllmartifact.Artifact
	err   error
}

func (m *mockArtifacts) Handle(_ context.Context, _ llmartifactquery.ListQuery) ([]domainllmartifact.Artifact, error) {
	if m.items != nil || m.err != nil {
		return m.items, m.err
	}
	return []domainllmartifact.Artifact{{
		ID:          uuid.MustParse("01960000-0000-7000-8000-0000000000d1"),
		MediaFileID: testutil.TestMediaID,
		Kind:        "chapters",
		Payload:     json.RawMessage(`{"chapters":[]}`),
		CreatedAt:   time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC),
	}}, nil
}

func mount(artifacts *mockArtifacts, withUser bool) *fiber.App {
	if artifacts == nil {
		artifacts = &mockArtifacts{}
	}
	h := handler.NewLLMArtifactHandler(artifacts)
	app := testutil.NewTestApp()
	if withUser {
		app.Get("/api/media/:id/llm-artifacts", testutil.WithUserWithoutProject(testutil.TestUserID), h.ListByMedia)
		return app
	}
	app.Get("/api/media/:id/llm-artifacts", h.ListByMedia)
	return app
}
