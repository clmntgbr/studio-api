package handler

import (
	timelinecmd "go-api/internal/application/command/timeline"
	timelinequery "go-api/internal/application/query/timeline"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type TimelineHandler struct {
	previewHandler      timelinePreviewHandler
	validateHandler     timelineValidateHandler
	getHandler          timelineGetHandler
	listVersionsHandler timelineListVersionsHandler
	getSubtitlesHandler timelineGetSubtitlesHandler
	getExportHandler    timelineGetExportHandler
}

func NewTimelineHandler(
	previewHandler timelinePreviewHandler,
	validateHandler timelineValidateHandler,
	getHandler timelineGetHandler,
	listVersionsHandler timelineListVersionsHandler,
	getSubtitlesHandler timelineGetSubtitlesHandler,
	getExportHandler timelineGetExportHandler,
) *TimelineHandler {
	return &TimelineHandler{
		previewHandler:      previewHandler,
		validateHandler:     validateHandler,
		getHandler:          getHandler,
		listVersionsHandler: listVersionsHandler,
		getSubtitlesHandler: getSubtitlesHandler,
		getExportHandler:    getExportHandler,
	}
}

type timelinePreviewBody struct {
	MediaID string `json:"mediaId" validate:"omitempty,uuid"`
}

func (h *TimelineHandler) Get(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	view, err := h.getHandler.Handle(c.Context(), timelinequery.GetTimelineQuery{MediaID: mediaID, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to get timeline")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewTimelineResponseFromView(view))
}

func (h *TimelineHandler) ListVersions(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	items, err := h.listVersionsHandler.Handle(c.Context(), timelinequery.ListVersionsQuery{MediaID: mediaID, OwnerUserID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to list timeline versions")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewTimelineVersionListResponse(items))
}

func (h *TimelineHandler) Preview(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body timelinePreviewBody
	if len(c.Body()) > 0 {
		if err := validation.BindBody(c, &body); err != nil {
			return err
		}
	}
	// Body mediaId is optional; path media is the source of truth.
	_ = body
	result, err := h.previewHandler.Handle(c.Context(), timelinecmd.PreviewCommand{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to preview timeline")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewTimelinePreviewResponse(mediaID.String(), result.Output))
}

func (h *TimelineHandler) Validate(c fiber.Ctx) error {
	return c.Status(fiber.StatusGone).JSON(fiber.Map{
		"message": "timeline validate removed; POST /media/:id/renders to render",
	})
}

func (h *TimelineHandler) GetSubtitlesASS(c fiber.Ctx) error {
	return h.getSubtitles(c, "ass")
}

func (h *TimelineHandler) GetSubtitlesSRT(c fiber.Ctx) error {
	return h.getSubtitles(c, "srt")
}

func (h *TimelineHandler) getSubtitles(c fiber.Ctx, format string) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var styleID *uuid.UUID
	if v := c.Query("styleId"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid styleId"})
		}
		styleID = &id
	}
	body, contentType, err := h.getSubtitlesHandler.Handle(c.Context(), timelinequery.GetSubtitlesQuery{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
		StyleID:     styleID,
		Format:      format,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to generate subtitles")
	}
	filename := "subtitles." + format
	c.Set("Content-Type", contentType+"; charset=utf-8")
	c.Set("Content-Disposition", `inline; filename="`+filename+`"`)
	return c.Status(fiber.StatusOK).SendString(body)
}

func (h *TimelineHandler) GetExportFCPXML(c fiber.Ctx) error {
	return h.getExport(c, "fcpxml")
}

func (h *TimelineHandler) GetExportEDL(c fiber.Ctx) error {
	return h.getExport(c, "edl")
}

func (h *TimelineHandler) GetExportOTIO(c fiber.Ctx) error {
	return h.getExport(c, "otio")
}

func (h *TimelineHandler) GetExportPremiere(c fiber.Ctx) error {
	return h.getExport(c, "premiere")
}

func (h *TimelineHandler) getExport(c fiber.Ctx, format string) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	body, contentType, filename, err := h.getExportHandler.Handle(c.Context(), timelinequery.GetExportQuery{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
		Format:      format,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to export timeline")
	}
	c.Set("Content-Type", contentType+"; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return c.Status(fiber.StatusOK).SendString(body)
}
