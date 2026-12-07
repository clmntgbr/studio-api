package textworker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	s3store "go-api/internal/infrastructure/storage/s3"
	"go-api/internal/studio/envelope"
	"go-api/internal/studio/topology"
	"go-api/internal/worker/runner"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Config struct {
	RabbitURL   string
	MediaBucket string
	WorkDir     string
	S3          s3store.Config
	Prefetch    int
}

type jobPayload struct {
	MediaID            string `json:"mediaId"`
	WordsKey           string `json:"wordsKey"`
	Language           string `json:"language"`
	DetectionLevel     string `json:"detectionLevel"`
	FillersEnabled     bool   `json:"fillersEnabled"`
	RepetitionsEnabled bool   `json:"repetitionsEnabled"`
	FalseStartsEnabled bool   `json:"falseStartsEnabled"`
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		RabbitURL:   os.Getenv("RABBITMQ_URL"),
		MediaBucket: runner.EnvOr("S3_BUCKET_MEDIA", "media"),
		WorkDir:     runner.EnvOr("WORK_DIR", "/tmp/work"),
		S3: s3store.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    runner.EnvOr("S3_REGION", "us-east-1"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
		},
		Prefetch: runner.EnvInt("TEXT_PREFETCH", 4),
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
	prefetch := cfg.Prefetch
	if prefetch <= 0 {
		prefetch = 4
	}
	return runner.Run(ctx, runner.Config{
		Name:      "worker-text",
		RabbitURL: cfg.RabbitURL,
		Consumers: []runner.Consumer{{
			Job:         "text",
			Tag:         "text",
			Prefetch:    prefetch,
			Concurrency: prefetch,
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
		_ = bus.Nack(d)
		return err
	}
	var req jobPayload
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.MediaID == "" || req.WordsKey == "" {
		return finish(ctx, bus, d, msg, runner.Result{Code: "INVALID_PAYLOAD", Message: "mediaId and wordsKey required"})
	}

	workDir := filepath.Join(cfg.WorkDir, "text-"+req.MediaID+"-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WORKDIR", Message: err.Error(), Retryable: true})
	}
	defer os.RemoveAll(workDir)

	_ = publishProgress(ctx, bus, msg, 10, "download", "Downloading words.json")
	local := filepath.Join(workDir, "words.json")
	if err := store.DownloadFile(ctx, cfg.MediaBucket, req.WordsKey, local); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "DOWNLOAD", Message: err.Error(), Retryable: true})
	}
	raw, err := os.ReadFile(local)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "READ", Message: err.Error(), Retryable: true})
	}
	var payload struct {
		Words []struct {
			Text          string `json:"text"`
			SourceStartMs int64  `json:"sourceStartMs"`
			SourceEndMs   int64  `json:"sourceEndMs"`
		} `json:"words"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "PARSE", Message: err.Error()})
	}
	words := make([]Word, 0, len(payload.Words))
	for i, w := range payload.Words {
		words = append(words, Word{Index: i, Text: w.Text, SourceStartMs: w.SourceStartMs, SourceEndMs: w.SourceEndMs})
	}

	_ = publishProgress(ctx, bus, msg, 50, "detect", "Running text rules")
	intervals := Detect(words, Options{
		Level:              req.DetectionLevel,
		FillersEnabled:     req.FillersEnabled,
		RepetitionsEnabled: req.RepetitionsEnabled,
		FalseStartsEnabled: req.FalseStartsEnabled,
	})

	outIntervals := make([]map[string]any, 0, len(intervals))
	for _, iv := range intervals {
		outIntervals = append(outIntervals, map[string]any{
			"kind":          iv.Kind,
			"sourceStartMs": iv.SourceStartMs,
			"sourceEndMs":   iv.SourceEndMs,
			"firstWord":     iv.FirstWord,
			"lastWord":      iv.LastWord,
		})
	}
	detectionsKey := fmt.Sprintf("media/%s/detections/text.json", req.MediaID)
	encoded, err := json.Marshal(map[string]any{
		"detector":  DetectorVersion,
		"intervals": outIntervals,
	})
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "ENCODE", Message: err.Error()})
	}
	tmp := filepath.Join(workDir, "text.json")
	if err := os.WriteFile(tmp, encoded, 0o644); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WRITE", Message: err.Error(), Retryable: true})
	}
	_ = publishProgress(ctx, bus, msg, 90, "upload", "Uploading text detections")
	if err := store.UploadFile(ctx, cfg.MediaBucket, detectionsKey, tmp, "application/json"); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "UPLOAD", Message: err.Error(), Retryable: true})
	}

	_ = publishProgress(ctx, bus, msg, 100, "done", "Text detection completed")
	return finish(ctx, bus, d, msg, runner.Result{OK: true, Output: map[string]any{
		"detectionsKey": detectionsKey,
		"detector":      DetectorVersion,
		"intervals":     outIntervals,
	}})
}

func finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, msg *envelope.Message, r runner.Result) error {
	return runner.Finish(ctx, bus, d, "text", msg, r)
}

func publishProgress(ctx context.Context, bus *topology.Bus, msg *envelope.Message, pct float64, stage, message string) error {
	return runner.PublishProgress(ctx, bus, "text", msg, pct, stage, message)
}
