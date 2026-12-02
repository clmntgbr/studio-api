package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-api/internal/media"

	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

		_ = godotenv.Load()

	cfg, err := media.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("worker-media config: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := media.Run(ctx, cfg); err != nil {
		slog.Error("worker-media stopped", "err", err)
		return
	}
}
