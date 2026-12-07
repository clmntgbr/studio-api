package handler

import (
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"

	"github.com/gofiber/fiber/v3"
)

type OutputPresetHandler struct {
	listHandler outputPresetListHandler
}

func NewOutputPresetHandler(listHandler outputPresetListHandler) *OutputPresetHandler {
	return &OutputPresetHandler{listHandler: listHandler}
}

func (h *OutputPresetHandler) List(c fiber.Ctx) error {
	if _, err := httpctx.GetUser(c); err != nil {
		return err
	}
	items, err := h.listHandler.Handle(c.Context())
	if err != nil {
		return httperr.Fail(err, "Failed to list output presets")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewOutputPresetListResponse(items))
}
