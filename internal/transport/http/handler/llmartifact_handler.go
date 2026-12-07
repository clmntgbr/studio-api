package handler

import (
	llmartifactquery "go-api/internal/application/query/llmartifact"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// LLMArtifactHandler serves the raw outputs of the LLM analysis (chapters,
// sponsors, viral clip candidates) of a media.
type LLMArtifactHandler struct {
	listHandler llmArtifactListHandler
}

func NewLLMArtifactHandler(listHandler llmArtifactListHandler) *LLMArtifactHandler {
	return &LLMArtifactHandler{listHandler: listHandler}
}

func (h *LLMArtifactHandler) ListByMedia(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	kind := c.Query("kind")
	items, err := h.listHandler.Handle(c.Context(), llmartifactquery.ListQuery{MediaID: mediaID, OwnerUserID: user.ID, Kind: kind})
	if err != nil {
		return httperr.Fail(err, "Failed to list LLM artifacts")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewLLMArtifactListResponse(items))
}
