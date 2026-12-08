package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-api/cmd/api/di"
	"go-api/internal/infrastructure/config"
	"go-api/internal/infrastructure/persistence/postgres"
	"go-api/internal/infrastructure/persistence/schema"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/middleware"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/healthcheck"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	env := config.Load()
	if err := env.ValidateForAPI(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	db, err := postgres.Open(postgres.Options{DSN: env.DatabaseURL})
	if err != nil {
		log.Fatalf("database: %v", err)
	}

	if err := schema.AssertModelsMatchDB(db); err != nil {
		log.Fatalf("schema check failed: %v", err)
	}

	fiberCfg := fiber.Config{
		AppName:         "Go API",
		ServerHeader:    "Go API",
		CaseSensitive:   true,
		StrictRouting:   true,
		UnescapePath:    true,
		BodyLimit:       10 * 1024 * 1024,
		ErrorHandler:    httperr.ErrorHandler,
		StructValidator: validation.StructValidator{},
	}
	if env.TrustProxy {
		fiberCfg.ProxyHeader = fiber.HeaderXForwardedFor
		fiberCfg.TrustProxy = true
		trustCfg := fiber.TrustProxyConfig{}
		if len(env.TrustProxyCIDRs) > 0 {
			trustCfg.Proxies = env.TrustProxyCIDRs
		} else {
			trustCfg.Private = true
		}
		fiberCfg.TrustProxyConfig = trustCfg
	}

	app := fiber.New(fiberCfg)

	// First, so every log line and error response of the request can carry its id.
	app.Use(requestid.New())
	app.Use(helmet.New())

	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c fiber.Ctx, e any) {
			slog.Error("panic recovered", "error", e, "request_id", requestid.FromContext(c), "method", c.Method(), "path", c.Path())
		},
		PanicHandler: func(c fiber.Ctx, _ any) error {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"message": "Internal error",
			})
		},
	}))

	app.Use(cors.New(cors.Config{
		AllowOrigins:     env.CORSAllowedOrigins,
		AllowMethods:     env.CORSAllowMethods,
		AllowHeaders:     env.CORSAllowHeaders,
		AllowCredentials: env.CORSAllowCredentials,
		// Lets the front read the request id of an error to match it with the server logs.
		ExposeHeaders: []string{fiber.HeaderXRequestID},
		MaxAge:        env.CORSMaxAge,
	}))

	skipHealth := func(c fiber.Ctx) bool {
		switch c.Path() {
		case healthcheck.LivenessEndpoint, healthcheck.ReadinessEndpoint, healthcheck.StartupEndpoint:
			return true
		default:
			return false
		}
	}

	app.Use(middleware.RequestLogger(skipHealth))

	if env.RateLimitMax > 0 {
		app.Use(limiter.New(limiter.Config{
			Max:        env.RateLimitMax,
			Expiration: time.Minute,
			Next:       skipHealth,
			LimitReached: func(c fiber.Ctx) error {
				return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
					"message": "Too many requests",
				})
			},
		}))
	}

	// Server-Timing exposes processing time to any client: development only.
	if !config.IsProduction(env.Environment) {
		app.Use(func(c fiber.Ctx) error {
			start := time.Now()
			err := c.Next()
			duration := time.Since(start)
			c.Append("Server-Timing", "app;dur="+duration.String())
			return err
		})
	}

	container, err := di.NewContainer(db, env)
	if err != nil {
		log.Fatalf("wiring: %v", err)
	}
	setupRoutes(app, container)

	addr := ":" + env.Port
	slog.Info("server listening", "port", env.Port)

	errCh := make(chan error, 1)
	go func() {
		if err := app.Listen(addr); err != nil {
			errCh <- err
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			slog.Error("server listen failed", "err", err)
		}
		return
	}

	if err := app.ShutdownWithTimeout(15 * time.Second); err != nil {
		slog.Error("server shutdown failed", "err", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		slog.Error("get database instance for close", "err", err)
		return
	}
	if err := sqlDB.Close(); err != nil {
		slog.Error("database close failed", "err", err)
	}
}
