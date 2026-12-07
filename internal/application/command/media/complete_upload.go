package media

import (
	"context"
	"errors"
	"fmt"

	"go-api/internal/application/apperr"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type CompleteUploadCommand struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
	UploadID    string
	Parts       []port.CompletedUploadPart
}

// CompleteUploadHandler assembles multipart parts in MinIO.
// Pipeline start is MarkSourceReady (also triggered by the MinIO object-created webhook).
type CompleteUploadHandler struct {
	media     domainmedia.WriteRepository
	storage   port.ObjectStorage
	bucket    string
	markReady *MarkSourceReadyHandler
}

func NewCompleteUploadHandler(
	media domainmedia.WriteRepository,
	storage port.ObjectStorage,
	bucket string,
	markReady *MarkSourceReadyHandler,
) *CompleteUploadHandler {
	return &CompleteUploadHandler{media: media, storage: storage, bucket: bucket, markReady: markReady}
}

func (h *CompleteUploadHandler) Handle(ctx context.Context, cmd CompleteUploadCommand) (*domainmedia.MediaFile, error) {
	if cmd.UploadID == "" || len(cmd.Parts) == 0 {
		return nil, apperr.Invalid("uploadId and parts are required")
	}
	m, err := RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if m.StorageKey == nil {
		return nil, domainmedia.ErrNotFound
	}
	if !m.IsUploading() && m.Status != domainmedia.StatusProcessing {
		return nil, errors.New("media is not awaiting upload")
	}

	// Idempotent re-complete: object may already exist after a previous success.
	if m.IsUploading() {
		if err := h.storage.CompleteMultipartUpload(ctx, h.bucket, *m.StorageKey, cmd.UploadID, cmd.Parts); err != nil {
			return nil, fmt.Errorf("complete multipart upload: %w", err)
		}
	}

	var sizePtr *int64
	if size, err := h.storage.HeadObjectSize(ctx, h.bucket, *m.StorageKey); err == nil && size > 0 {
		sizePtr = &size
	}

	// Shared post-source path (same as MinIO webhook / fetch result).
	if err := h.markReady.Handle(ctx, MarkSourceReadyCommand{
		MediaID:   m.ID,
		SourceKey: *m.StorageKey,
		SizeBytes: sizePtr,
	}); err != nil {
		return nil, err
	}

	updated, err := h.media.GetByID(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, domainmedia.ErrNotFound
	}
	return updated, nil
}
