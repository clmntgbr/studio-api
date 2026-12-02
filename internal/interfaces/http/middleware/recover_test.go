package middleware_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"go-api/internal/interfaces/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

func TestRecoverMiddleware_ReturnsJSON500(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: validation.FiberErrorHandler})
	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
		PanicHandler: func(c fiber.Ctx, _ any) error {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Internal error"})
		},
	}))
	app.Get("/panic", func(fiber.Ctx) error {
		panic("boom")
	})
	app.Get("/ok", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusNoContent)
	})

	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/panic", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("panic status=%d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["message"] != "Internal error" {
		t.Fatalf("message=%q", body["message"])
	}

	resp2, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/ok", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != fiber.StatusNoContent {
		t.Fatalf("follow-up status=%d", resp2.StatusCode)
	}
}
