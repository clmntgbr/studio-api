package media

import (
	"path/filepath"
	"strings"

	"go-api/internal/application/apperr"
)

var (
	// ErrInvalidUploadExtension is returned when the client filename extension is not allowed.
	ErrInvalidUploadExtension = apperr.Invalid("Invalid file extension")
)

var allowedUploadExtensions = map[string]struct{}{
	"mp4":  {},
	"mov":  {},
	"mkv":  {},
	"webm": {},
	"mp3":  {},
	"wav":  {},
	"m4a":  {},
}

// uploadSourceExtension returns a whitelisted extension for the storage key, or an error.
func uploadSourceExtension(filename string) (string, error) {
	if strings.Contains(filename, "..") {
		return "", ErrInvalidUploadExtension
	}
	base := filepath.Base(filename)
	if base == "" || base == "." || base == ".." {
		return "", ErrInvalidUploadExtension
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(base)), ".")
	if ext == "" || len(ext) > 8 {
		return "", ErrInvalidUploadExtension
	}
	if _, ok := allowedUploadExtensions[ext]; !ok {
		return "", ErrInvalidUploadExtension
	}
	return ext, nil
}
