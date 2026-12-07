package render

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"go-api/internal/application/apperr"
	rendercmd "go-api/internal/application/command/render"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

type DownloadQuery struct {
	OwnerUserID uuid.UUID
	// ID is a render_batch id (preferred) or legacy encode id.
	ID          uuid.UUID
	Part        int // 0 = auto (single file or zip); 1..N = flat index across batch keys
	RangeHeader string
}

type DownloadResult struct {
	Stream   *port.ObjectStream
	Filename string
}

type DownloadHandler struct {
	repo         domainrender.ReadRepository
	media        domainmedia.WriteRepository
	storage      port.ObjectStorage
	renderBucket string
}

func NewDownloadHandler(
	repo domainrender.ReadRepository,
	media domainmedia.WriteRepository,
	storage port.ObjectStorage,
	renderBucket string,
) *DownloadHandler {
	return &DownloadHandler{
		repo:         repo,
		media:        media,
		storage:      storage,
		renderBucket: renderBucket,
	}
}

func (h *DownloadHandler) Handle(ctx context.Context, q DownloadQuery) (*DownloadResult, error) {
	if err := h.assertOwned(ctx, q.ID, q.OwnerUserID); err != nil {
		return nil, err
	}
	keys, label, err := h.resolveKeys(ctx, q.ID)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, apperr.Conflict("render output missing")
	}

	// Explicit part request: always a single object (flat index over batch keys).
	if q.Part > 0 {
		if q.Part > len(keys) {
			return nil, domainrender.ErrNotFound
		}
		filename := fmt.Sprintf("%s-part-%02d.mp4", label, q.Part)
		return h.openObject(ctx, keys[q.Part-1], filename, q.RangeHeader)
	}

	if len(keys) == 1 {
		filename := fmt.Sprintf("%s.mp4", label)
		return h.openObject(ctx, keys[0], filename, q.RangeHeader)
	}

	stream, err := h.zipObjects(ctx, keys)
	if err != nil {
		return nil, err
	}
	return &DownloadResult{
		Stream:   stream,
		Filename: fmt.Sprintf("%s.zip", label),
	}, nil
}

func (h *DownloadHandler) assertOwned(ctx context.Context, id, owner uuid.UUID) error {
	if batch, err := h.repo.GetBatchByID(ctx, id); err != nil {
		return err
	} else if batch != nil {
		_, err := rendercmd.RequireBatchOwned(ctx, h.media, h.repo, id, owner)
		return err
	}
	_, err := rendercmd.RequireRenderOwned(ctx, h.media, h.repo, id, owner)
	return err
}

// resolveKeys loads a batch (or legacy encode) and collects all completed output keys.
// Master contributes storage_key + output_parts (split); each clip contributes its keys.
func (h *DownloadHandler) resolveKeys(ctx context.Context, id uuid.UUID) ([]string, string, error) {
	batch, err := h.repo.GetBatchByID(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if batch != nil {
		// Download whatever completed in the batch (master file + split parts + clips).
		keys := make([]string, 0)
		for i := range batch.Outputs {
			o := &batch.Outputs[i]
			if o.Status != domainrender.StatusCompleted {
				continue
			}
			keys = append(keys, domainrender.CollectOutputKeys(o)...)
		}
		if len(keys) == 0 {
			return nil, "", apperr.Conflict("render is not ready")
		}
		return keys, "render-" + batch.ID.String(), nil
	}

	// Legacy: treat id as encode id (pre-batch clients / old bookmarks).
	r, err := h.repo.FindByID(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if r == nil {
		return nil, "", domainrender.ErrNotFound
	}
	if r.Status != domainrender.StatusCompleted {
		return nil, "", apperr.Conflict("render is not ready")
	}
	keys := domainrender.CollectOutputKeys(r)
	if len(keys) == 0 {
		return nil, "", apperr.Conflict("render output missing")
	}
	return keys, "render-" + r.ID.String(), nil
}

func (h *DownloadHandler) openObject(ctx context.Context, key, filename, rangeHeader string) (*DownloadResult, error) {
	stream, err := h.storage.GetObjectStream(ctx, h.renderBucket, key, rangeHeader)
	if err != nil {
		return nil, fmt.Errorf("open render object: %w", err)
	}
	if stream.ContentType == "" {
		stream.ContentType = "video/mp4"
	}
	return &DownloadResult{
		Stream:   stream,
		Filename: filename,
	}, nil
}

func (h *DownloadHandler) zipObjects(ctx context.Context, keys []string) (*port.ObjectStream, error) {
	pr, pw := io.Pipe()
	go func() {
		zw := zip.NewWriter(pw)
		var writeErr error
		defer func() {
			if writeErr != nil {
				_ = zw.Close()
				_ = pw.CloseWithError(writeErr)
				return
			}
			if err := zw.Close(); err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			_ = pw.Close()
		}()

		usedNames := map[string]int{}
		for _, key := range keys {
			if err := ctx.Err(); err != nil {
				writeErr = err
				return
			}
			obj, err := h.storage.GetObjectStream(ctx, h.renderBucket, key, "")
			if err != nil {
				writeErr = fmt.Errorf("open render object: %w", err)
				return
			}
			name := zipEntryName(key, usedNames)
			w, err := zw.Create(name)
			if err != nil {
				_ = obj.Body.Close()
				writeErr = err
				return
			}
			_, err = io.Copy(w, obj.Body)
			_ = obj.Body.Close()
			if err != nil {
				writeErr = err
				return
			}
		}
	}()

	return &port.ObjectStream{
		Body:          pr,
		ContentType:   "application/zip",
		ContentLength: -1,
		StatusCode:    200,
	}, nil
}

func zipEntryName(key string, used map[string]int) string {
	base := path.Base(key)
	if base == "" || base == "." || base == "/" {
		base = "part.mp4"
	}
	n := used[base]
	used[base] = n + 1
	if n == 0 {
		return base
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return fmt.Sprintf("%s-%d%s", stem, n+1, ext)
}
