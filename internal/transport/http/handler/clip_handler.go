package handler

import (
	"strings"

	clipcmd "go-api/internal/application/command/clip"
	rendercmd "go-api/internal/application/command/render"
	clipquery "go-api/internal/application/query/clip"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type ClipHandler struct {
	listHandler    clipListHandler
	createHandler  clipCreateHandler
	updateHandler  clipUpdateHandler
	analyzeHandler clipAnalyzeHandler
	getHandler     clipGetHandler
	renderHandler  clipRenderHandler
}

func NewClipHandler(
	listHandler clipListHandler,
	createHandler clipCreateHandler,
	updateHandler clipUpdateHandler,
	analyzeHandler clipAnalyzeHandler,
	getHandler clipGetHandler,
	renderHandler clipRenderHandler,
) *ClipHandler {
	return &ClipHandler{
		listHandler:    listHandler,
		createHandler:  createHandler,
		updateHandler:  updateHandler,
		analyzeHandler: analyzeHandler,
		getHandler:     getHandler,
		renderHandler:  renderHandler,
	}
}

type createClipBody struct {
	MediaFileID   string  `json:"mediaFileId" validate:"required,uuid"`
	SourceStartMs int64   `json:"sourceStartMs" validate:"gte=0"`
	SourceEndMs   int64   `json:"sourceEndMs" validate:"required,gt=0"`
	Title         *string `json:"title" validate:"omitempty,max=200"`
}

type updateClipBody struct {
	Selected      *bool     `json:"selected"`
	SourceStartMs *int64    `json:"sourceStartMs" validate:"omitempty,gte=0"`
	SourceEndMs   *int64    `json:"sourceEndMs" validate:"omitempty,gt=0"`
	Title         *string   `json:"title" validate:"omitempty,max=200"`
	Description   *string   `json:"description" validate:"omitempty,max=4000"`
	Hashtags      *[]string `json:"hashtags" validate:"omitempty,dive,max=64"`
}

type analyzeClipsBody struct {
	MediaID string `json:"mediaId" validate:"required,uuid"`
}

type renderClipBody struct {
	PresetID        string  `json:"presetId" validate:"omitempty,uuid"`
	SubtitleStyleID *string `json:"subtitleStyleId" validate:"omitempty,uuid"`
	BurnSubtitles   *bool   `json:"burnSubtitles"`
	Force           *bool   `json:"force"`
}

// Default vertical preset seed id (migrations/00005_output_presets_seed.sql).
var defaultVerticalPresetID = uuid.MustParse("01960000-0000-7000-8000-0000000000a2")

func (h *ClipHandler) ListByMedia(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	items, err := h.listHandler.Handle(c.Context(), clipquery.ListQuery{MediaID: mediaID, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to list clips")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewClipListResponse(items))
}

// NumberedPack returns selected clips as a CapCut-style 001.mp4, 002.mp4… manifest.
func (h *ClipHandler) NumberedPack(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	items, err := h.listHandler.Handle(c.Context(), clipquery.ListQuery{MediaID: mediaID, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to list clips")
	}
	format := strings.ToLower(c.Query("format", "json"))
	pack := presenter.NewNumberedClipsPack(items)
	if format == "txt" || format == "manifest" {
		c.Set("Content-Type", "text/plain; charset=utf-8")
		c.Set("Content-Disposition", `attachment; filename="clips-pack.txt"`)
		return c.Status(fiber.StatusOK).SendString(presenter.NumberedClipsManifestText(pack))
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"clips": pack})
}

func (h *ClipHandler) Create(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body createClipBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	bodyMediaID := uuid.MustParse(body.MediaFileID)
	if bodyMediaID != mediaID {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "mediaFileId must match media id in path"})
	}
	out, err := h.createHandler.Handle(c.Context(), clipcmd.CreateCommand{
		OwnerUserID:   user.ID,
		MediaFileID:   mediaID,
		SourceStartMs: body.SourceStartMs,
		SourceEndMs:   body.SourceEndMs,
		Title:         body.Title,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to create clip")
	}
	return c.Status(fiber.StatusCreated).JSON(presenter.NewClipResponse(out))
}

func (h *ClipHandler) Update(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid clip id"})
	}
	var body updateClipBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	out, err := h.updateHandler.Handle(c.Context(), clipcmd.UpdateCommand{
		OwnerUserID:   user.ID,
		ClipID:        id,
		Selected:      body.Selected,
		SourceStartMs: body.SourceStartMs,
		SourceEndMs:   body.SourceEndMs,
		Title:         body.Title,
		Description:   body.Description,
		Hashtags:      body.Hashtags,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to update clip")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewClipResponse(out))
}

func (h *ClipHandler) Analyze(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body analyzeClipsBody
	if len(c.Body()) > 0 {
		if err := validation.BindBody(c, &body); err != nil {
			return err
		}
		if body.MediaID != "" {
			parsed, err := uuid.Parse(body.MediaID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id in body"})
			}
			if parsed != mediaID {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "mediaId must match media id in path"})
			}
		}
	}
	if err := h.analyzeHandler.Handle(c.Context(), clipcmd.AnalyzeCommand{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
	}); err != nil {
		return httperr.Fail(err, "Failed to start clip analysis")
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"message": "LLM analysis queued"})
}

func (h *ClipHandler) Render(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	clipID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid clip id"})
	}
	var body renderClipBody
	if len(c.Body()) > 0 {
		if err := validation.BindBody(c, &body); err != nil {
			return err
		}
	}
	presetID := defaultVerticalPresetID
	if body.PresetID != "" {
		presetID = uuid.MustParse(body.PresetID)
	}
	var styleID *uuid.UUID
	if body.SubtitleStyleID != nil && *body.SubtitleStyleID != "" {
		id := uuid.MustParse(*body.SubtitleStyleID)
		styleID = &id
	}
	burnSubs := body.BurnSubtitles != nil && *body.BurnSubtitles
	force := body.Force != nil && *body.Force
	clip, err := h.getHandler.Handle(c.Context(), clipquery.GetQuery{ID: clipID, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to load clip")
	}
	r, err := h.renderHandler.Handle(c.Context(), rendercmd.CreateCommand{
		OwnerUserID:     user.ID,
		MediaID:         clip.MediaFileID,
		PresetID:        presetID,
		Kind:            "clip",
		SubtitleStyleID: styleID,
		BurnSubtitles:   burnSubs,
		ClipID:          &clipID,
		Force:           force,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to create clip render")
	}
	return c.Status(fiber.StatusAccepted).JSON(presenter.NewRenderResponse(r))
}
