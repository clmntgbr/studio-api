package httperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go-api/internal/application/apperr"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/paginate"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
)

func TestResolve(t *testing.T) {
	secret := errors.New(`pq: relation "media_file" does not exist`)
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantMsg    string
	}{
		{"validation", &validation.Error{Message: "Validation failed", Fields: map[string]string{"url": "is required"}}, 400, "Validation failed"},
		{"invalid", apperr.Invalid("kind must be master"), 400, "kind must be master"},
		{"not found", apperr.NotFound("Transcript not found"), 404, "Transcript not found"},
		{"conflict", fmt.Errorf("update clip: %w", apperr.Conflict("media is not ready")), 409, "media is not ready"},
		{"unprocessable", apperr.Unprocessable("x"), 422, "x"},
		{"domain sentinel", fmt.Errorf("load: %w", domainmedia.ErrNotFound), 404, "Media not found"},
		{"subtitle style sentinel", domainsubtitlestyle.ErrNotFound, 404, "Subtitle style not found"},
		{"invalid sort", paginate.ErrInvalidSort, 400, "Invalid sortBy"},
		{"fiber error", fiber.NewError(fiber.StatusRequestEntityTooLarge, "Request Entity Too Large"), 413, "Request Entity Too Large"},
		{"fail keeps known kind", Fail(apperr.Conflict("media is not editable"), "Failed to update"), 409, "media is not editable"},
		{"fail fallback", Fail(secret, "Failed to list media"), 500, "Failed to list media"},
		{"unknown", secret, 500, "Internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := Resolve(tt.err)
			if status != tt.wantStatus || body["message"] != tt.wantMsg {
				t.Fatalf("got %d %v, want %d %q", status, body, tt.wantStatus, tt.wantMsg)
			}
		})
	}
}

func TestErrorHandler_NeverEchoesInternalErrors(t *testing.T) {
	secret := `pq: password authentication failed for user "studio"`
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/plain", func(fiber.Ctx) error { return errors.New(secret) })
	app.Get("/fail", func(fiber.Ctx) error { return Fail(errors.New(secret), "Failed to load") })

	for _, path := range []string{"/plain", "/fail"} {
		resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != fiber.StatusInternalServerError {
			t.Fatalf("%s: status = %d", path, resp.StatusCode)
		}
		if strings.Contains(string(raw), "password") {
			t.Fatalf("%s: body leaks the internal error: %s", path, raw)
		}
		if ct := resp.Header.Get(fiber.HeaderContentType); !strings.HasPrefix(ct, fiber.MIMEApplicationJSON) {
			t.Fatalf("%s: content type = %q, want JSON", path, ct)
		}
	}
}

func TestErrorHandler_ValidationBody(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/", func(fiber.Ctx) error {
		return &validation.Error{Message: "Validation failed", Fields: map[string]string{"name": "is required"}}
	})
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Message string            `json:"message"`
		Errors  map[string]string `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 400 || body.Message != "Validation failed" || body.Errors["name"] != "is required" {
		t.Fatalf("got %d %+v", resp.StatusCode, body)
	}
}

func TestFail_Nil(t *testing.T) {
	if Fail(nil, "x") != nil {
		t.Fatal("Fail(nil) must be nil")
	}
}
