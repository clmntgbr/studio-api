package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestError_WrapAndUnwrap(t *testing.T) {
	cause := errors.New("db down")
	err := fmt.Errorf("create clip: %w", Wrap(KindConflict, "media is not ready", cause))

	e, ok := As(err)
	if !ok {
		t.Fatal("As did not find *Error in the chain")
	}
	if e.Kind != KindConflict || e.Msg != "media is not ready" {
		t.Fatalf("got kind=%v msg=%q", e.Kind, e.Msg)
	}
	if !errors.Is(err, cause) {
		t.Fatal("cause must stay reachable with errors.Is")
	}
	if got := e.Error(); got != "media is not ready: db down" {
		t.Fatalf("Error() = %q", got)
	}
}

func TestSentinelIdentity(t *testing.T) {
	sentinel := Invalid("x")
	if !errors.Is(fmt.Errorf("wrap: %w", sentinel), sentinel) {
		t.Fatal("a sentinel built with Invalid must match itself through wrapping")
	}
	if _, ok := As(errors.New("plain")); ok {
		t.Fatal("plain errors are not *Error")
	}
}
