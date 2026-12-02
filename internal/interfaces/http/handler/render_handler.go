package handler

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	cmdrender "go-api/internal/application/command/render"
	queryrender "go-api/internal/application/query/render"
	httpctx "go-api/internal/interfaces/http/context"
	"go-api/internal/interfaces/http/httperr"
	"go-api/internal/interfaces/http/presenter"
	"go-api/internal/interfaces/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type RenderHandler struct {
	createHandler      renderCreateHandler
	createBatchHandler renderCreateBatchHandler
	cancelHandler      renderCancelHandler
	getHandler         renderGetHandler
	listHandler        renderListHandler
	downloadHandler    renderDownloadHandler
}

func NewRenderHandler(
	createHandler renderCreateHandler,
	createBatchHandler renderCreateBatchHandler,
	cancelHandler renderCancelHandler,
	getHandler renderGetHandler,
	listHandler renderListHandler,
	downloadHandler renderDownloadHandler,
) *RenderHandler {
	return &RenderHandler{
		createHandler:      createHandler,
		createBatchHandler: createBatchHandler,
		cancelHandler:      cancelHandler,
		getHandler:         getHandler,
		listHandler:        listHandler,
		downloadHandler:    downloadHandler,
	}
}

type createRenderBody struct {
	PresetID        string  `json:"presetId" validate:"required,uuid"`
	Kind            string  `json:"kind" validate:"omitempty,oneof=master clip audio custom"`
	SubtitleStyleID *string `json:"subtitleStyleId" validate:"omitempty,uuid"`
	BurnSubtitles   *bool   `json:"burnSubtitles"`
	ClipID          *string `json:"clipId" validate:"omitempty,uuid"`
	Force           *bool   `json:"force"`
	// Batch fields: when includeMaster / clipIds present, create a batch.
	IncludeMaster *bool    `json:"includeMaster"`
	ClipIDs       []string `json:"clipIds" validate:"omitempty,max=50,dive,uuid"`
	ClipPresetID  *string  `json:"clipPresetId" validate:"omitempty,uuid"`
}

func (h *RenderHandler) Create(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body createRenderBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	presetID := uuid.MustParse(body.PresetID)
	var styleID *uuid.UUID
	if body.SubtitleStyleID != nil && *body.SubtitleStyleID != "" {
		id := uuid.MustParse(*body.SubtitleStyleID)
		styleID = &id
	}
	burnSubs := body.BurnSubtitles != nil && *body.BurnSubtitles
	force := body.Force != nil && *body.Force

	useBatch := body.IncludeMaster != nil || len(body.ClipIDs) > 0
	if useBatch {
		includeMaster := false
		if body.IncludeMaster != nil {
			includeMaster = *body.IncludeMaster
		}
		clipIDs := make([]uuid.UUID, 0, len(body.ClipIDs))
		for _, raw := range body.ClipIDs {
			clipIDs = append(clipIDs, uuid.MustParse(raw))
		}
		var clipPreset *uuid.UUID
		if body.ClipPresetID != nil && *body.ClipPresetID != "" {
			id := uuid.MustParse(*body.ClipPresetID)
			clipPreset = &id
		}
		batch, err := h.createBatchHandler.Handle(c.Context(), cmdrender.CreateBatchCommand{
			OwnerUserID:     user.ID,
			MediaID:         mediaID,
			PresetID:        presetID,
			ClipPresetID:    clipPreset,
			SubtitleStyleID: styleID,
			BurnSubtitles:   burnSubs,
			Force:           force,
			IncludeMaster:   includeMaster,
			ClipIDs:         clipIDs,
		})
		if err != nil {
			return mapRenderCreateError(c, err)
		}
		return c.Status(fiber.StatusAccepted).JSON(presenter.NewRenderBatchResponse(batch))
	}

	var clipID *uuid.UUID
	if body.ClipID != nil && *body.ClipID != "" {
		id := uuid.MustParse(*body.ClipID)
		clipID = &id
	}
	r, err := h.createHandler.Handle(c.Context(), cmdrender.CreateCommand{
		OwnerUserID:     user.ID,
		MediaID:         mediaID,
		PresetID:        presetID,
		Kind:            body.Kind,
		SubtitleStyleID: styleID,
		BurnSubtitles:   burnSubs,
		ClipID:          clipID,
		Force:           force,
	})
	if err != nil {
		return mapRenderCreateError(c, err)
	}
	return c.Status(fiber.StatusAccepted).JSON(presenter.NewRenderResponse(r))
}

func mapRenderCreateError(c fiber.Ctx, err error) error {
	if strings.Contains(err.Error(), "media is not ready") || strings.Contains(err.Error(), "media is not editable") {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error()})
	}
	if strings.Contains(err.Error(), "must be validated") {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"message": err.Error()})
	}
	if httperr.IsNotFound(err) || strings.Contains(err.Error(), "not ready") || strings.Contains(err.Error(), "no segments") || strings.Contains(err.Error(), "no overlapping") {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": err.Error()})
	}
	if strings.Contains(err.Error(), "must be") || strings.Contains(err.Error(), "required") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
	}
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": err.Error()})
}

func (h *RenderHandler) ListByMedia(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	items, err := h.listHandler.Handle(c.Context(), queryrender.ListQuery{MediaID: mediaID, OwnerUserID: user.ID})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to list renders"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewRenderBatchListResponse(items))
}

func (h *RenderHandler) GetByID(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid render id"})
	}
	r, err := h.getHandler.Handle(c.Context(), queryrender.GetQuery{ID: id, OwnerUserID: user.ID})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Render not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to get render"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewRenderResponse(r))
}

func (h *RenderHandler) Cancel(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid render id"})
	}
	r, err := h.cancelHandler.Handle(c.Context(), cmdrender.CancelCommand{RenderID: id, OwnerUserID: user.ID})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Render not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to cancel render"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewRenderResponse(r))
}

// Download streams a batch (or legacy encode) through the API.
// Batch download includes master file + masterSplit parts + completed clips (1 file or zip).
func (h *RenderHandler) Download(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid render id"})
	}
	part := 0
	if raw := strings.TrimSpace(c.Query("part")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid part"})
		}
		part = n
	}
	out, err := h.downloadHandler.Handle(c.Context(), queryrender.DownloadQuery{
		OwnerUserID: user.ID,
		ID:          id,
		Part:        part,
		RangeHeader: c.Get("Range"),
	})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": err.Error()})
		}
		if strings.Contains(err.Error(), "not ready") || strings.Contains(err.Error(), "missing") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to download render"})
	}

	stream := out.Stream
	defer stream.Body.Close()

	c.Set("Accept-Ranges", "bytes")
	c.Set("Content-Type", stream.ContentType)
	c.Set("Cache-Control", "private, max-age=60")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, out.Filename))
	if stream.ContentRange != "" {
		c.Set("Content-Range", stream.ContentRange)
	}
	if stream.ContentLength > 0 {
		c.Set("Content-Length", strconv.FormatInt(stream.ContentLength, 10))
	}

	status := stream.StatusCode
	if status == 0 {
		status = fiber.StatusOK
	}
	c.Status(status)

	_, err = io.Copy(c.Response().BodyWriter(), stream.Body)
	return err
}
