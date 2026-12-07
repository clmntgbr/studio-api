// Package httperr turns the errors returned by HTTP handlers into responses.
// Handlers return errors; ErrorHandler is the only place that picks the status
// code, writes the JSON body and logs server errors.
package httperr

import (
	"errors"
	"log/slog"

	"go-api/internal/application/apperr"
	domainclip "go-api/internal/domain/clip"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/paginate"
	domainrender "go-api/internal/domain/render"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/validation"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

// internalMessage is the public message of a server error that has no fallback.
const internalMessage = "Internal error"

// domainErrors maps domain sentinels (the domain cannot import apperr) to a
// status and a public message.
var domainErrors = []struct {
	err    error
	status int
	msg    string
}{
	{domainmedia.ErrNotFound, fiber.StatusNotFound, "Media not found"},
	{domainrender.ErrNotFound, fiber.StatusNotFound, "Render not found"},
	{domaintimeline.ErrNotFound, fiber.StatusNotFound, "Timeline not found"},
	{domainclip.ErrNotFound, fiber.StatusNotFound, "Clip not found"},
	{domainsubtitlestyle.ErrNotFound, fiber.StatusNotFound, "Subtitle style not found"},
	{domaindetection.ErrNotFound, fiber.StatusNotFound, "Override not found"},
	{paginate.ErrInvalidSort, fiber.StatusBadRequest, "Invalid sortBy"},
	// Every route reading the user is behind the auth middleware, so this only
	// happens on a wiring mistake; 401 keeps the historical response.
	{httpctx.ErrNoUser, fiber.StatusUnauthorized, "Unauthorized"},
}

var kindStatus = map[apperr.Kind]int{
	apperr.KindInvalid:       fiber.StatusBadRequest,
	apperr.KindNotFound:      fiber.StatusNotFound,
	apperr.KindConflict:      fiber.StatusConflict,
	apperr.KindUnprocessable: fiber.StatusUnprocessableEntity,
}

// failure carries the public message sent when the wrapped error maps to
// nothing known (HTTP 500).
type failure struct {
	msg string
	err error
}

func (f *failure) Error() string { return f.msg + ": " + f.err.Error() }
func (f *failure) Unwrap() error { return f.err }

// Fail wraps err for ErrorHandler. If err (or its chain) is a known error, its
// own status and message win; otherwise the response is 500 with publicMsg.
// The text of err is never sent to the client.
func Fail(err error, publicMsg string) error {
	if err == nil {
		return nil
	}
	return &failure{msg: publicMsg, err: err}
}

// ErrorHandler is the Fiber error handler of the API.
func ErrorHandler(c fiber.Ctx, err error) error {
	status, body := Resolve(err)
	if status >= fiber.StatusInternalServerError {
		slog.Error("request failed",
			"request_id", requestid.FromContext(c),
			"method", c.Method(),
			"path", c.Path(),
			"status", status,
			"err", err,
		)
	}
	return c.Status(status).JSON(body)
}

// Resolve returns the status code and JSON body for err.
func Resolve(err error) (int, fiber.Map) {
	var ve *validation.Error
	if errors.As(err, &ve) {
		body := fiber.Map{"message": ve.Message}
		if ve.Fields != nil {
			body["errors"] = ve.Fields
		}
		return fiber.StatusBadRequest, body
	}
	if ae, ok := apperr.As(err); ok {
		if status, known := kindStatus[ae.Kind]; known {
			return status, fiber.Map{"message": ae.Msg}
		}
	}
	for _, d := range domainErrors {
		if errors.Is(err, d.err) {
			return d.status, fiber.Map{"message": d.msg}
		}
	}
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return fe.Code, fiber.Map{"message": fe.Message}
	}
	var f *failure
	if errors.As(err, &f) {
		return fiber.StatusInternalServerError, fiber.Map{"message": f.msg}
	}
	return fiber.StatusInternalServerError, fiber.Map{"message": internalMessage}
}
