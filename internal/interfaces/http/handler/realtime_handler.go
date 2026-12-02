package handler

import (
	"errors"

	domainmedia "go-api/internal/domain/media"
	httpctx "go-api/internal/interfaces/http/context"
	"go-api/internal/interfaces/http/presenter"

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
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized",
		})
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

	connection, err := h.connectionCreator.CreateConnectionInfo(user.ID, mediaID)
	if err != nil {
		if mediaID != nil && errors.Is(err, domainmedia.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"message": "Media not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to create realtime connection",
		})
	}

	return c.Status(fiber.StatusOK).JSON(presenter.NewRealtimeConnectionResponse(connection))
}
