package handler

import (
	"errors"
	"strings"

	cmdmedia "go-api/internal/application/command/media"
	querymedia "go-api/internal/application/query/media"
	"go-api/internal/domain/paginate"
	"go-api/internal/domain/port"
	httpctx "go-api/internal/interfaces/http/context"
	"go-api/internal/interfaces/http/httperr"
	"go-api/internal/interfaces/http/presenter"
	"go-api/internal/interfaces/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type MediaHandler struct {
	initiateHandler     mediaInitiateUploadHandler
	presignHandler      mediaPresignPartsHandler
	completeHandler     mediaCompleteUploadHandler
	fromURLHandler      mediaFromURLHandler
	deleteHandler       mediaDeleteHandler
	getHandler          mediaGetHandler
	listHandler         mediaListHandler
	updateConfigHandler mediaUpdateConfigurationHandler
	getConfigHandler    mediaGetConfigurationHandler
	reanalyzeHandler    mediaReanalyzeHandler
	listStepRunsHandler mediaListStepRunsHandler
}

func NewMediaHandler(
	initiateHandler mediaInitiateUploadHandler,
	presignHandler mediaPresignPartsHandler,
	completeHandler mediaCompleteUploadHandler,
	fromURLHandler mediaFromURLHandler,
	deleteHandler mediaDeleteHandler,
	getHandler mediaGetHandler,
	listHandler mediaListHandler,
	updateConfigHandler mediaUpdateConfigurationHandler,
	getConfigHandler mediaGetConfigurationHandler,
	reanalyzeHandler mediaReanalyzeHandler,
	listStepRunsHandler mediaListStepRunsHandler,
) *MediaHandler {
	return &MediaHandler{
		initiateHandler:     initiateHandler,
		presignHandler:      presignHandler,
		completeHandler:     completeHandler,
		fromURLHandler:      fromURLHandler,
		deleteHandler:       deleteHandler,
		getHandler:          getHandler,
		listHandler:         listHandler,
		updateConfigHandler: updateConfigHandler,
		getConfigHandler:    getConfigHandler,
		reanalyzeHandler:    reanalyzeHandler,
		listStepRunsHandler: listStepRunsHandler,
	}
}

type initiateUploadBody struct {
	Filename  string `json:"filename" validate:"required,min=1,max=512"`
	MimeType  string `json:"mimeType" validate:"omitempty,max=100"`
	SizeBytes int64  `json:"sizeBytes" validate:"omitempty,min=0"`
	PartCount int32  `json:"partCount" validate:"omitempty,min=1,max=10000"`
}

type presignPartsBody struct {
	UploadID    string  `json:"uploadId" validate:"required"`
	PartNumbers []int32 `json:"partNumbers" validate:"required,min=1,dive,min=1"`
}

type completeUploadBody struct {
	UploadID string `json:"uploadId" validate:"required"`
	Parts    []struct {
		PartNumber int32  `json:"partNumber" validate:"required,min=1"`
		ETag       string `json:"etag" validate:"required"`
	} `json:"parts" validate:"required,min=1,dive"`
}

type fromURLBody struct {
	URL string `json:"url" validate:"required,url"`
}

func (h *MediaHandler) InitiateUpload(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	var body initiateUploadBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	if body.PartCount == 0 {
		body.PartCount = 1
	}
	result, err := h.initiateHandler.Handle(c.Context(), cmdmedia.InitiateUploadCommand{
		OwnerUserID: user.ID,
		Filename:    body.Filename,
		MimeType:    body.MimeType,
		SizeBytes:   body.SizeBytes,
		PartCount:   body.PartCount,
	})
	if err != nil {
		if errors.Is(err, cmdmedia.ErrInvalidUploadExtension) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid file extension"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to initiate upload"})
	}
	return c.Status(fiber.StatusCreated).JSON(presenter.NewInitiateUploadResponse(result))
}

func (h *MediaHandler) PresignParts(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body presignPartsBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	parts, err := h.presignHandler.Handle(c.Context(), cmdmedia.PresignPartsCommand{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
		UploadID:    body.UploadID,
		PartNumbers: body.PartNumbers,
	})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to presign parts"})
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"parts": presenter.NewUploadPartsResponse(parts)})
}

func (h *MediaHandler) CompleteUpload(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body completeUploadBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	parts := make([]port.CompletedUploadPart, 0, len(body.Parts))
	for _, p := range body.Parts {
		parts = append(parts, port.CompletedUploadPart{PartNumber: p.PartNumber, ETag: p.ETag})
	}
	m, err := h.completeHandler.Handle(c.Context(), cmdmedia.CompleteUploadCommand{
		OwnerUserID: user.ID,
		MediaID:     mediaID,
		UploadID:    body.UploadID,
		Parts:       parts,
	})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to complete upload"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewMediaResponseFromEntity(m))
}

func (h *MediaHandler) FromURL(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	var body fromURLBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	m, err := h.fromURLHandler.Handle(c.Context(), cmdmedia.FromURLCommand{
		OwnerUserID: user.ID,
		URL:         body.URL,
	})
	if err != nil {
		if errors.Is(err, cmdmedia.ErrInvalidURL) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid or blocked url"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to create media from url"})
	}
	return c.Status(fiber.StatusCreated).JSON(presenter.NewMediaResponseFromEntity(m))
}

func (h *MediaHandler) List(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	var listQuery paginate.PaginateQuery
	if err := c.Bind().Query(&listQuery); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid query parameters",
			"errors":  err.Error(),
		})
	}
	sortBy, orderBy := listQuery.SortBy, listQuery.OrderBy
	listQuery.Normalize()
	if sortBy == "" {
		listQuery.SortBy = "created_at"
	}
	if orderBy == "" {
		listQuery.OrderBy = paginate.OrderByDesc
	}
	views, total, err := h.listHandler.Handle(c.Context(), querymedia.ListMediaQuery{
		OwnerUserID: user.ID,
		Query:       listQuery,
	})
	if err != nil {
		if errors.Is(err, paginate.ErrInvalidSort) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid sortBy"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to list media"})
	}
	return c.Status(fiber.StatusOK).JSON(paginate.NewPaginateResponse(
		presenter.NewMediaListResponseFromViews(views),
		int(total),
		listQuery,
	))
}

func (h *MediaHandler) GetByID(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	view, err := h.getHandler.Handle(c.Context(), querymedia.GetMediaQuery{ID: id, OwnerUserID: user.ID})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to get media"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewMediaResponseFromView(*view))
}

func (h *MediaHandler) Delete(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	if err := h.deleteHandler.Handle(c.Context(), cmdmedia.DeleteMediaCommand{ID: id, OwnerUserID: user.ID}); err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to delete media"})
	}
	return c.SendStatus(fiber.StatusNoContent)
}

type updateConfigurationBody struct {
	SilenceEnabled       *bool    `json:"silenceEnabled"`
	ThresholdMode        *string  `json:"thresholdMode" validate:"omitempty,oneof=auto manual"`
	SilenceThresholdDB   *float64 `json:"silenceThresholdDb"`
	DetectionLevel       *string  `json:"detectionLevel" validate:"omitempty,oneof=gentle standard aggressive"`
	SilenceMinDurationMs *int     `json:"silenceMinDurationMs" validate:"omitempty,min=0"`
	PaddingBeforeMs      *int     `json:"paddingBeforeMs" validate:"omitempty,min=0"`
	PaddingAfterMs       *int     `json:"paddingAfterMs" validate:"omitempty,min=0"`
	SpeechMinDurationMs  *int     `json:"speechMinDurationMs" validate:"omitempty,min=0"`
	CutContextMs         *int     `json:"cutContextMs" validate:"omitempty,min=0,max=30000"`
	FillersEnabled       *bool    `json:"fillersEnabled"`
	RepetitionsEnabled   *bool    `json:"repetitionsEnabled"`
	FalseStartsEnabled   *bool    `json:"falseStartsEnabled"`
	MasterSplit          *string  `json:"masterSplit" validate:"omitempty,max=64"`
	BurnSubtitles        *bool    `json:"burnSubtitles"`
	RenderMaster         *bool    `json:"renderMaster"`
	BlurFill             *bool    `json:"blurFill"`
	// Empty string clears the preset; non-empty must be a UUID (validated below).
	OutputPresetID *string `json:"outputPresetId" validate:"omitempty"`
	// Empty string clears; non-empty must be a UUID.
	SubtitleStyleID *string `json:"subtitleStyleId" validate:"omitempty"`
}

type reanalyzeBody struct {
	Steps []string `json:"steps" validate:"omitempty,dive,oneof=silence text llm scenes reframe"`
}

func (h *MediaHandler) ListSteps(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	out, err := h.listStepRunsHandler.Handle(c.Context(), querymedia.ListStepRunsQuery{MediaID: id, OwnerUserID: user.ID})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to list media steps"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewMediaStepsResponse(out.Steps, out.Runs))
}

func (h *MediaHandler) GetConfiguration(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	cfg, err := h.getConfigHandler.Handle(c.Context(), querymedia.GetConfigurationQuery{MediaID: id, OwnerUserID: user.ID})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Configuration not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to get configuration"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewMediaConfigurationResponse(cfg))
}

func (h *MediaHandler) UpdateConfiguration(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body updateConfigurationBody
	if err := validation.BindBody(c, &body); err != nil {
		return err
	}
	var presetID *uuid.UUID
	clearPreset := false
	if body.OutputPresetID != nil {
		if *body.OutputPresetID == "" {
			clearPreset = true
		} else {
			parsed, err := uuid.Parse(*body.OutputPresetID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid outputPresetId"})
			}
			presetID = &parsed
		}
	}
	var styleID *uuid.UUID
	clearStyle := false
	if body.SubtitleStyleID != nil {
		if *body.SubtitleStyleID == "" {
			clearStyle = true
		} else {
			parsed, err := uuid.Parse(*body.SubtitleStyleID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid subtitleStyleId"})
			}
			styleID = &parsed
		}
	}
	cfg, err := h.updateConfigHandler.Handle(c.Context(), cmdmedia.UpdateConfigurationCommand{
		OwnerUserID:          user.ID,
		MediaID:              id,
		SilenceEnabled:       body.SilenceEnabled,
		ThresholdMode:        body.ThresholdMode,
		SilenceThresholdDB:   body.SilenceThresholdDB,
		DetectionLevel:       body.DetectionLevel,
		SilenceMinDurationMs: body.SilenceMinDurationMs,
		PaddingBeforeMs:      body.PaddingBeforeMs,
		PaddingAfterMs:       body.PaddingAfterMs,
		SpeechMinDurationMs:  body.SpeechMinDurationMs,
		CutContextMs:         body.CutContextMs,
		FillersEnabled:       body.FillersEnabled,
		RepetitionsEnabled:   body.RepetitionsEnabled,
		FalseStartsEnabled:   body.FalseStartsEnabled,
		MasterSplit:          body.MasterSplit,
		BurnSubtitles:        body.BurnSubtitles,
		RenderMaster:         body.RenderMaster,
		BlurFill:             body.BlurFill,
		OutputPresetID:       presetID,
		ClearOutputPresetID:  clearPreset,
		SubtitleStyleID:      styleID,
		ClearSubtitleStyleID: clearStyle,
	})
	if err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		if strings.Contains(err.Error(), "media is not ready") || strings.Contains(err.Error(), "media is not editable") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error()})
		}
		if strings.Contains(err.Error(), "must be") || strings.Contains(err.Error(), "masterSplit") || strings.Contains(err.Error(), "cutContextMs") {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to update configuration"})
	}
	return c.Status(fiber.StatusOK).JSON(presenter.NewMediaConfigurationResponse(cfg))
}

func (h *MediaHandler) Reanalyze(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid media id"})
	}
	var body reanalyzeBody
	if len(c.Body()) > 0 {
		if err := validation.BindBody(c, &body); err != nil {
			return err
		}
	}
	if err := h.reanalyzeHandler.Handle(c.Context(), cmdmedia.ReanalyzeCommand{
		OwnerUserID: user.ID,
		MediaID:     id,
		Steps:       body.Steps,
	}); err != nil {
		if httperr.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Media not found"})
		}
		if strings.Contains(err.Error(), "media is not editable") || strings.Contains(err.Error(), "media is not ready") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error()})
		}
		if strings.Contains(err.Error(), "not ready") || strings.Contains(err.Error(), "unsupported") {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to reanalyze"})
	}
	return c.SendStatus(fiber.StatusAccepted)
}
