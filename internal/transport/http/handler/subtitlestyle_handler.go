package handler

import (
	"bytes"
	"encoding/json"

	subtitlestylecmd "go-api/internal/application/command/subtitlestyle"
	subtitlestylequery "go-api/internal/application/query/subtitlestyle"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

const maxSubtitleStyleSettingsBytes = 16 * 1024

func validateSubtitleStyleSettings(settings json.RawMessage) bool {
	if len(settings) == 0 {
		return true
	}
	if len(settings) > maxSubtitleStyleSettingsBytes {
		return false
	}
	trimmed := bytes.TrimSpace(settings)
	if len(trimmed) == 0 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return false
	}
	return json.Valid(settings)
}

type SubtitleStyleHandler struct {
	createHandler subtitleStyleCreateHandler
	updateHandler subtitleStyleUpdateHandler
	deleteHandler subtitleStyleDeleteHandler
	getHandler    subtitleStyleGetHandler
	listHandler   subtitleStyleListHandler
}

func NewSubtitleStyleHandler(
	createHandler subtitleStyleCreateHandler,
	updateHandler subtitleStyleUpdateHandler,
	deleteHandler subtitleStyleDeleteHandler,
	getHandler subtitleStyleGetHandler,
	listHandler subtitleStyleListHandler,
) *SubtitleStyleHandler {
	return &SubtitleStyleHandler{
		createHandler: createHandler,
		updateHandler: updateHandler,
		deleteHandler: deleteHandler,
		getHandler:    getHandler,
		listHandler:   listHandler,
	}
}

type subtitleStyleBody struct {
	Name           string          `json:"name" validate:"required,min=1,max=100"`
	FontFamily     *string         `json:"fontFamily" validate:"omitempty,max=255"`
	FontSize       *int            `json:"fontSize" validate:"omitempty,min=8,max=200"`
	BaseColor      *string         `json:"baseColor" validate:"omitempty,max=9"`
	HighlightColor *string         `json:"highlightColor" validate:"omitempty,max=9"`
	OutlineColor   *string         `json:"outlineColor" validate:"omitempty,max=9"`
	OutlineSize    *int            `json:"outlineSize" validate:"omitempty,min=0,max=20"`
	WordsPerLine   *int            `json:"wordsPerLine" validate:"omitempty,min=2,max=4"`
	Position       *string         `json:"position" validate:"omitempty,oneof=top middle bottom"`
	Uppercase      *bool           `json:"uppercase"`
	Settings       json.RawMessage `json:"settings"`
}

type subtitleStyleUpdateBody struct {
	Name           *string         `json:"name" validate:"omitempty,min=1,max=100"`
	FontFamily     *string         `json:"fontFamily" validate:"omitempty,max=255"`
	FontSize       *int            `json:"fontSize" validate:"omitempty,min=8,max=200"`
	BaseColor      *string         `json:"baseColor" validate:"omitempty,max=9"`
	HighlightColor *string         `json:"highlightColor" validate:"omitempty,max=9"`
	OutlineColor   *string         `json:"outlineColor" validate:"omitempty,max=9"`
	OutlineSize    *int            `json:"outlineSize" validate:"omitempty,min=0,max=20"`
	WordsPerLine   *int            `json:"wordsPerLine" validate:"omitempty,min=2,max=4"`
	Position       *string         `json:"position" validate:"omitempty,oneof=top middle bottom"`
	Uppercase      *bool           `json:"uppercase"`
	Settings       json.RawMessage `json:"settings"`
}

func (h *SubtitleStyleHandler) List(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	items, err := h.listHandler.Handle(c.Context(), subtitlestylequery.ListQuery{OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to list subtitle styles")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewSubtitleStyleListResponse(items))
}

func (h *SubtitleStyleHandler) GetByID(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid style id"})
	}
	s, err := h.getHandler.Handle(c.Context(), subtitlestylequery.GetQuery{ID: id, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to get subtitle style")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewSubtitleStyleResponse(s))
}

func (h *SubtitleStyleHandler) Create(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	var body subtitleStyleBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	if !validateSubtitleStyleSettings(body.Settings) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid settings"})
	}
	s, err := h.createHandler.Handle(c.Context(), subtitlestylecmd.CreateCommand{
		OwnerUserID:    user.ID,
		Name:           body.Name,
		FontFamily:     body.FontFamily,
		FontSize:       body.FontSize,
		BaseColor:      body.BaseColor,
		HighlightColor: body.HighlightColor,
		OutlineColor:   body.OutlineColor,
		OutlineSize:    body.OutlineSize,
		WordsPerLine:   body.WordsPerLine,
		Position:       body.Position,
		Uppercase:      body.Uppercase,
		Settings:       body.Settings,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to create subtitle style")
	}
	return c.Status(fiber.StatusCreated).JSON(presenter.NewSubtitleStyleResponse(s))
}

func (h *SubtitleStyleHandler) Update(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid style id"})
	}
	var body subtitleStyleUpdateBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	if !validateSubtitleStyleSettings(body.Settings) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid settings"})
	}
	s, err := h.updateHandler.Handle(c.Context(), subtitlestylecmd.UpdateCommand{
		OwnerUserID:    user.ID,
		ID:             id,
		Name:           body.Name,
		FontFamily:     body.FontFamily,
		FontSize:       body.FontSize,
		BaseColor:      body.BaseColor,
		HighlightColor: body.HighlightColor,
		OutlineColor:   body.OutlineColor,
		OutlineSize:    body.OutlineSize,
		WordsPerLine:   body.WordsPerLine,
		Position:       body.Position,
		Uppercase:      body.Uppercase,
		Settings:       body.Settings,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to update subtitle style")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewSubtitleStyleResponse(s))
}

func (h *SubtitleStyleHandler) Delete(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid style id"})
	}
	if err := h.deleteHandler.Handle(c.Context(), subtitlestylecmd.DeleteCommand{ID: id, OwnerUserID: user.ID}); err != nil {
		return httperr.Fail(err, "Failed to delete subtitle style")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
