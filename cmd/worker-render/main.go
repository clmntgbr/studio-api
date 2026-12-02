package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"go-api/internal/renderworker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

		_ = godotenv.Load()
	cfg, err := renderworker.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := renderworker.Run(ctx, cfg); err != nil {
		slog.Error("worker-render stopped", "err", err)
		return
	}
}
