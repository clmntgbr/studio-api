package fetchworker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	s3store "go-api/internal/infrastructure/storage/s3"
	"go-api/internal/studio/envelope"
	"go-api/internal/studio/joberr"
	"go-api/internal/studio/topology"
	"go-api/internal/worker/pipeline"
	"go-api/internal/worker/runner"

	amqp "github.com/rabbitmq/amqp091-go"
)

const jobType = "fetch"

type Config struct {
	RabbitURL   string
	MediaBucket string
	WorkDir     string
	Concurrency int
	S3          s3store.Config
	YTDLP       pipeline.YTDLPConfig
}

type FetchPayload struct {
	MediaID        string `json:"mediaId"`
	URL            string `json:"url"`
	MaxSizeBytes   int64  `json:"maxSizeBytes,omitempty"`
	MaxDurationSec int    `json:"maxDurationSec,omitempty"`
}

type FetchResult struct {
	SourceKey string           `json:"sourceKey"`
	Title     string           `json:"title,omitempty"`
	SizeBytes int64            `json:"sizeBytes"`
	SHA256    string           `json:"sha256"`
	Origin    *pipeline.Origin `json:"origin,omitempty"`
}

func LoadConfigFromEnv() (Config, error) {
	concurrency := runner.EnvInt("FETCH_CONCURRENCY", 2)
	cfg := Config{
		RabbitURL:   os.Getenv("RABBITMQ_URL"),
		MediaBucket: runner.EnvOr("S3_BUCKET_MEDIA", "media"),
		WorkDir:     runner.EnvOr("WORK_DIR", "/tmp/work"),
		Concurrency: concurrency,
		S3: s3store.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    runner.EnvOr("S3_REGION", "us-east-1"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
		},
		YTDLP: pipeline.YTDLPConfig{
			Bin:           runner.EnvOr("YTDLP_BIN", "yt-dlp"),
			MaxFilesizeMB: runner.EnvInt("YTDLP_MAX_FILESIZE_MB", 8000),
			MaxDurationS:  runner.EnvInt("YTDLP_MAX_DURATION_S", 14400),
			MaxHeight:     runner.EnvInt("YTDLP_MAX_HEIGHT", 720),
			CookiesFile:   os.Getenv("YTDLP_COOKIES_FILE"),
		},
	}
	if cfg.RabbitURL == "" {
		return cfg, fmt.Errorf("RABBITMQ_URL is required")
	}
	if cfg.S3.Endpoint == "" || cfg.S3.AccessKey == "" || cfg.S3.SecretKey == "" {
		return cfg, fmt.Errorf("S3_ENDPOINT, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	return cfg, nil
}

func Run(ctx context.Context, cfg Config) error {
	store, err := s3store.New(cfg.S3)
	if err != nil {
		return err
	}
	return runner.Run(ctx, runner.Config{
		Name:      "worker-fetch",
		RabbitURL: cfg.RabbitURL,
		Consumers: []runner.Consumer{{
			Job:         jobType,
			Prefetch:    cfg.Concurrency,
			Concurrency: cfg.Concurrency,
			RetryTTLMs:  runner.DefaultRetryTTLMs,
			Handle: func(ctx context.Context, bus *topology.Bus, d amqp.Delivery) error {
				return handle(ctx, bus, store, cfg, d)
			},
		}},
	})
}

func handle(ctx context.Context, bus *topology.Bus, store *s3store.Client, cfg Config, d amqp.Delivery) error {
	msg, err := envelope.Parse(d.Body)
	if err != nil {
		slog.Error("invalid job envelope", "worker", "worker-fetch", "err", err)
		return bus.Nack(d)
	}

	var req FetchPayload
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.MediaID == "" || req.URL == "" {
		return finish(ctx, bus, d, msg, jobType, runner.Result{Code: "INVALID_PAYLOAD", Message: "mediaId and url are required"})
	}

	ytCfg := cfg.YTDLP
	if req.MaxSizeBytes > 0 {
		ytCfg.MaxFilesizeMB = int(req.MaxSizeBytes / (1024 * 1024))
		if ytCfg.MaxFilesizeMB <= 0 {
			ytCfg.MaxFilesizeMB = 1
		}
	}
	if req.MaxDurationSec > 0 {
		ytCfg.MaxDurationS = req.MaxDurationSec
	}

	workDir := filepath.Join(cfg.WorkDir, "fetch-"+req.MediaID+"-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return finish(ctx, bus, d, msg, jobType, runner.Result{Code: "WORKDIR", Message: err.Error(), Retryable: true})
	}
	defer os.RemoveAll(workDir)

	_ = publishProgress(ctx, bus, msg, jobType, 5, "download", "Fetching source")

	localPath, origin, err := pipeline.DownloadURL(ctx, ytCfg, req.URL, workDir)
	if err != nil {
		ce := joberr.Classify(err)
		return finish(ctx, bus, d, msg, jobType, runner.Result{Code: ce.Code, Message: ce.Message, Retryable: ce.Class == joberr.ErrorRetryable})
	}

	ext := strings.TrimPrefix(filepath.Ext(localPath), ".")
	if ext == "" {
		ext = "mp4"
	}
	sourceKey := fmt.Sprintf("media/%s/source/original.%s", req.MediaID, ext)
	sha, size, err := pipeline.FileSHA256(localPath)
	if err != nil {
		return finish(ctx, bus, d, msg, jobType, runner.Result{Code: "HASH", Message: err.Error(), Retryable: true})
	}

	_ = publishProgress(ctx, bus, msg, jobType, 80, "upload", "Uploading source")
	if err := store.UploadFile(ctx, cfg.MediaBucket, sourceKey, localPath, pipeline.ContentTypeForExt(ext)); err != nil {
		return finish(ctx, bus, d, msg, jobType, runner.Result{Code: "UPLOAD", Message: err.Error(), Retryable: true})
	}

	out := FetchResult{
		SourceKey: sourceKey,
		SizeBytes: size,
		SHA256:    sha,
		Origin:    origin,
	}
	if origin != nil {
		out.Title = origin.Title
	}
	_ = publishProgress(ctx, bus, msg, jobType, 100, "done", "Fetch completed")
	return finish(ctx, bus, d, msg, jobType, runner.Result{OK: true, Output: out})
}

func finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, msg *envelope.Message, job string, r runner.Result) error {
	return runner.Finish(ctx, bus, d, job, msg, r)
}

func publishProgress(ctx context.Context, bus *topology.Bus, msg *envelope.Message, job string, pct float64, stage, message string) error {
	return runner.PublishProgress(ctx, bus, job, msg, pct, stage, message)
}
