package httperr

import (
	"errors"

	domainclip "go-api/internal/domain/clip"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	domaintimeline "go-api/internal/domain/timeline"

	"github.com/gofiber/fiber/v3"
)

// IsNotFound reports whether err is a domain not-found sentinel.
func IsNotFound(err error) bool {
	return errors.Is(err, domainmedia.ErrNotFound) ||
		errors.Is(err, domainrender.ErrNotFound) ||
		errors.Is(err, domaintimeline.ErrNotFound) ||
		errors.Is(err, domainclip.ErrNotFound) ||
		errors.Is(err, domainsubtitlestyle.ErrNotFound) ||
		errors.Is(err, domaindetection.ErrNotFound)
}

// NotFoundOr500 writes a 404 JSON response when err matches a domain not-found sentinel.
// Returns true when the response was written (return nil from the HTTP handler).
func NotFoundOr500(c fiber.Ctx, err error, notFoundMsg string) bool {
	if !IsNotFound(err) {
		return false
	}
	_ = c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": notFoundMsg})
	return true
}
