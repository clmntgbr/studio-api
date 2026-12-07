package middleware_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/middleware"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func TestRequestLogger_LogsStatusSetByErrorHandler(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	app := fiber.New(fiber.Config{ErrorHandler: httperr.ErrorHandler})
	app.Use(requestid.New())
	app.Use(middleware.RequestLogger(func(c fiber.Ctx) bool { return c.Path() == "/livez" }))
	app.Get("/boom", func(fiber.Ctx) error { return errors.New("boom") })
	app.Get("/livez", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	for _, path := range []string{"/boom", "/livez"} {
		resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if path == "/boom" && resp.StatusCode != fiber.StatusInternalServerError {
			t.Fatalf("status = %d", resp.StatusCode)
		}
	}

	var line map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err == nil && m["msg"] == "http request" {
			if line != nil {
				t.Fatalf("skipped path was logged: %s", l)
			}
			line = m
		}
	}
	if line == nil {
		t.Fatalf("no request line logged: %s", buf.String())
	}
	if line["status"] != float64(500) || line["path"] != "/boom" || line["request_id"] == "" {
		t.Fatalf("unexpected log line: %v", line)
	}
}
