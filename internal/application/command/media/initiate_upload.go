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

type InitiateUploadCommand struct {
	OwnerUserID uuid.UUID
	Filename    string
	MimeType    string
	SizeBytes   int64
	PartCount   int32
}

type InitiateUploadResult struct {
	MediaID  uuid.UUID
	UploadID string
	Bucket   string
	Key      string
	Parts    []port.UploadPartURL
}

type InitiateUploadHandler struct {
	tx      port.TxManager
	media   domainmedia.WriteRepository
	outbox  port.OutboxRepository
	storage port.ObjectStorage
	bucket  string
	public  string
	clock   port.Clock
}

func NewInitiateUploadHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	outbox port.OutboxRepository,
	storage port.ObjectStorage,
	bucket, publicEndpoint string,
	clock port.Clock,
) *InitiateUploadHandler {
	return &InitiateUploadHandler{
		tx:      tx,
		media:   media,
		outbox:  outbox,
		storage: storage,
		bucket:  bucket,
		public:  publicEndpoint,
		clock:   clock,
	}
}

func (h *InitiateUploadHandler) Handle(ctx context.Context, cmd InitiateUploadCommand) (*InitiateUploadResult, error) {
	if cmd.Filename == "" {
		return nil, apperr.Invalid("filename is required")
	}
	if cmd.PartCount <= 0 {
		cmd.PartCount = 1
	}
	if cmd.PartCount > 10000 {
		return nil, errors.New("partCount too large")
	}

	ext, err := uploadSourceExtension(cmd.Filename)
	if err != nil {
		return nil, err
	}
	m := domainmedia.NewUpload(h.clock, cmd.OwnerUserID, cmd.Filename, 0)
	if cmd.MimeType != "" {
		mt := cmd.MimeType
		m.MimeType = &mt
	}
	if cmd.SizeBytes > 0 {
		sz := cmd.SizeBytes
		m.SizeBytes = &sz
	}
	key := fmt.Sprintf("media/%s/source/original.%s", m.ID.String(), ext)
	m.StorageKey = &key

	cfg := domainmedia.DefaultConfiguration(h.clock, m.ID)
	renderStep := domainmedia.NewProcessingStep(h.clock, m.ID, domainmedia.StepRender)

	var uploadID string
	err = h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := h.media.Save(txCtx, m); err != nil {
			return err
		}
		if err := h.media.SaveConfiguration(txCtx, cfg); err != nil {
			return err
		}
		if err := h.media.SaveStep(txCtx, renderStep); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return nil, fmt.Errorf("create media: %w", err)
	}

	uploadID, err = h.storage.CreateMultipartUpload(ctx, h.bucket, key, cmd.MimeType)
	if err != nil {
		return nil, fmt.Errorf("initiate multipart upload: %w", err)
	}

	parts := make([]int32, 0, cmd.PartCount)
	for i := int32(1); i <= cmd.PartCount; i++ {
		parts = append(parts, i)
	}
	urls, err := h.storage.PresignUploadParts(ctx, h.bucket, key, uploadID, parts, 0, h.public)
	if err != nil {
		_ = h.storage.AbortMultipartUpload(ctx, h.bucket, key, uploadID)
		return nil, fmt.Errorf("presign upload parts: %w", err)
	}

	return &InitiateUploadResult{
		MediaID:  m.ID,
		UploadID: uploadID,
		Bucket:   h.bucket,
		Key:      key,
		Parts:    urls,
	}, nil
}
