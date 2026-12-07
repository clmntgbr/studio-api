package silenceworker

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
	"go-api/internal/worker/pipeline"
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
	MediaID            string   `json:"mediaId"`
	AudioKey           string   `json:"audioKey"`
	ThresholdMode      string   `json:"thresholdMode"`
	SilenceThresholdDB *float64 `json:"silenceThresholdDb"`
	NoiseFloorOffsetDb *float64 `json:"noiseFloorOffsetDb"`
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
		Prefetch: runner.EnvInt("SILENCE_PREFETCH", 2),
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
		prefetch = 2
	}
	return runner.Run(ctx, runner.Config{
		Name:      "worker-silence",
		RabbitURL: cfg.RabbitURL,
		Consumers: []runner.Consumer{{
			Job:         "silence",
			Tag:         "silence",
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
		runner.LogNackErr("silence", bus.Nack(d))
		return err
	}
	var req jobPayload
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.MediaID == "" || req.AudioKey == "" {
		return finish(ctx, bus, d, msg, runner.Result{Code: "INVALID_PAYLOAD", Message: "mediaId and audioKey required"})
	}
	if req.ThresholdMode == "" {
		req.ThresholdMode = "auto"
	}
	offsetDb := 9.0 // standard auto offset above noise floor, when the producer sends none
	if req.NoiseFloorOffsetDb != nil {
		offsetDb = *req.NoiseFloorOffsetDb
	}

	workDir := filepath.Join(cfg.WorkDir, "silence-"+req.MediaID+"-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WORKDIR", Message: err.Error(), Retryable: true})
	}
	defer os.RemoveAll(workDir)

	local := filepath.Join(workDir, "analysis.wav")
	if err := store.DownloadFile(ctx, cfg.MediaBucket, req.AudioKey, local); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "DOWNLOAD", Message: err.Error(), Retryable: true})
	}

	runner.LogProgressErr("silence", publishProgress(ctx, bus, msg, 10, "detect", "Measuring noise floor"))
	result, err := pipeline.DetectSilence(ctx, local, req.ThresholdMode, req.SilenceThresholdDB, offsetDb)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "SILENCE", Message: err.Error()})
	}

	detectionsKey := fmt.Sprintf("media/%s/detections/silence.json", req.MediaID)
	raw, err := json.Marshal(result)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "ENCODE", Message: err.Error()})
	}
	tmp := filepath.Join(workDir, "silence.json")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WRITE", Message: err.Error(), Retryable: true})
	}
	runner.LogProgressErr("silence", publishProgress(ctx, bus, msg, 80, "upload", "Uploading silence detections"))
	if err := store.UploadFile(ctx, cfg.MediaBucket, detectionsKey, tmp, "application/json"); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "UPLOAD", Message: err.Error(), Retryable: true})
	}

	runner.LogProgressErr("silence", publishProgress(ctx, bus, msg, 100, "done", "Silence detection completed"))
	return finish(ctx, bus, d, msg, runner.Result{OK: true, Output: map[string]any{
		"detectionsKey":         detectionsKey,
		"noiseFloorDb":          result.NoiseFloorDb,
		"calculatedThresholdDb": result.CalculatedThresholdDb,
		"intervals":             result.Intervals,
	}})
}

func finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, msg *envelope.Message, r runner.Result) error {
	return runner.Finish(ctx, bus, d, "silence", msg, r)
}

func publishProgress(ctx context.Context, bus *topology.Bus, msg *envelope.Message, pct float64, stage, message string) error {
	return runner.PublishProgress(ctx, bus, "silence", msg, pct, stage, message)
}
