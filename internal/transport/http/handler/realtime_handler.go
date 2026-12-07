package handler

import (
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type RealtimeHandler struct {
	connectionCreator realtimeConnectionCreator
}

func NewRealtimeHandler(connectionCreator realtimeConnectionCreator) *RealtimeHandler {
	return &RealtimeHandler{connectionCreator: connectionCreator}
}

func (h *RealtimeHandler) GetConnection(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}

	var mediaID *uuid.UUID
	if raw := c.Query("mediaId"); raw != "" {
		id, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": "Invalid query parameters",
				"errors":  map[string]string{"mediaId": "must be a valid UUID"},
			})
		}
		mediaID = &id
	}

	connection, err := h.connectionCreator.CreateConnectionInfo(c.Context(), user.ID, mediaID)
	if err != nil {
		return httperr.Fail(err, "Failed to create realtime connection")
	}

	return c.Status(fiber.StatusOK).JSON(presenter.NewRealtimeConnectionResponse(connection))
}
