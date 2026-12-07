package handler

import (
	transcriptquery "go-api/internal/application/query/transcript"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type TranscriptHandler struct {
	getHandler    transcriptGetHandler
	getSRTHandler transcriptGetSRTHandler
}

func NewTranscriptHandler(getHandler transcriptGetHandler, getSRTHandler transcriptGetSRTHandler) *TranscriptHandler {
	return &TranscriptHandler{getHandler: getHandler, getSRTHandler: getSRTHandler}
}

func (h *TranscriptHandler) GetByMedia(c fiber.Ctx) error {
	if _, err := httpctx.GetUser(c); err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var fromMs, toMs *int64
	if v := c.Query("fromMs"); v != "" {
		n, err := parseInt64Query(v)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid fromMs"})
		}
		fromMs = &n
	}
	if v := c.Query("toMs"); v != "" {
		n, err := parseInt64Query(v)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid toMs"})
		}
		toMs = &n
	}
	if fromMs != nil && toMs != nil && *fromMs > *toMs {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "fromMs must be <= toMs"})
	}
	view, err := h.getHandler.Handle(c.Context(), transcriptquery.GetTranscriptQuery{
		MediaID: mediaID,
		FromMs:  fromMs,
		ToMs:    toMs,
	})
	if err != nil {
		return httperr.Fail(err, "Failed to get transcript")
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewTranscriptResponse(view))
}

func (h *TranscriptHandler) GetSRT(c fiber.Ctx) error {
	if _, err := httpctx.GetUser(c); err != nil {
		return err
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	srt, err := h.getSRTHandler.Handle(c.Context(), transcriptquery.GetSRTQuery{MediaID: mediaID})
	if err != nil {
		return httperr.Fail(err, "Failed to export transcript srt")
	}
	c.Set("Content-Type", "application/x-subrip; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="transcript.srt"`)
	return c.Status(fiber.StatusOK).SendString(srt)
}
