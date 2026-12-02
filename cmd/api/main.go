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
	"go-api/internal/infrastructure/persistence/schema"
	"go-api/internal/interfaces/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/healthcheck"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

func main() {
	env := config.Load()
	if err := env.ValidateForAPI(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	db := config.ConnectDatabase(env)

	if err := schema.AssertModelsMatchDB(db); err != nil {
		log.Fatalf("schema check failed: %v", err)
	}

	fiberCfg := fiber.Config{
		AppName:       "Go API",
		ServerHeader:  "Go API",
		CaseSensitive: true,
		StrictRouting: true,
		UnescapePath:  true,
		BodyLimit:     10 * 1024 * 1024,
		ErrorHandler:  validation.FiberErrorHandler,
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

	app.Use(helmet.New())

	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c fiber.Ctx, e any) {
			slog.Error("panic recovered", "error", e, "method", c.Method(), "path", c.Path())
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
		MaxAge:           env.CORSMaxAge,
	}))

	skipHealth := func(c fiber.Ctx) bool {
		switch c.Path() {
		case healthcheck.LivenessEndpoint, healthcheck.ReadinessEndpoint, healthcheck.StartupEndpoint:
			return true
		default:
			return false
		}
	}

	app.Use(logger.New(logger.Config{
		Format: "[${ip}]:${status} - ${method} ${path}\n",
		Next:   skipHealth,
	}))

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

	app.Use(func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		duration := time.Since(start)
		c.Append("Server-Timing", "app;dur="+duration.String())
		return err
	})

	container := di.NewContainer(db, env)
	setupRoutes(app, container)

	addr := ":" + env.Port
	log.Println("Server is running on port", env.Port)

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
		log.Println("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			log.Printf("server listen failed: %v", err)
		}
		return
	}

	if err := app.ShutdownWithTimeout(15 * time.Second); err != nil {
		log.Printf("server shutdown failed: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Printf("failed to get database instance for close: %v", err)
		return
	}
	if err := sqlDB.Close(); err != nil {
		log.Printf("database close failed: %v", err)
	}
}
