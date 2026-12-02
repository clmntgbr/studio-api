package httperr

import (
	"testing"

	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
)

func TestIsNotFound_subtitleStyle(t *testing.T) {
	if !IsNotFound(domainsubtitlestyle.ErrNotFound) {
		t.Fatal("expected subtitle style ErrNotFound")
	}
}
