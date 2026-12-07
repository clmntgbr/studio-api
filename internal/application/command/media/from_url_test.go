package media

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeURLValidator struct {
	err   error
	calls int
}

func (f *fakeURLValidator) Validate(_ context.Context, _ string) error {
	f.calls++
	return f.err
}

func TestFromURLHandler_RejectsInvalidURL(t *testing.T) {
	cause := errors.New("url host resolves to a blocked address")
	tests := []struct {
		name      string
		url       string
		validator *fakeURLValidator
		wantCalls int
		wantCause error
	}{
		{name: "empty url", url: "", validator: &fakeURLValidator{}, wantCalls: 0},
		{name: "validator rejects", url: "http://127.0.0.1/x", validator: &fakeURLValidator{err: cause}, wantCalls: 1, wantCause: cause},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Repositories and publishers are nil: a rejected URL must return before touching them.
			h := NewFromURLHandler(nil, nil, nil, nil, tt.validator, nil)
			m, err := h.Handle(context.Background(), FromURLCommand{OwnerUserID: uuid.New(), URL: tt.url})
			if m != nil {
				t.Fatalf("media = %+v, want nil", m)
			}
			if !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("err = %v, want ErrInvalidURL", err)
			}
			if tt.wantCause != nil && !errors.Is(err, tt.wantCause) {
				t.Fatalf("err = %v, want it to wrap %v", err, tt.wantCause)
			}
			if tt.validator.calls != tt.wantCalls {
				t.Fatalf("validator calls = %d, want %d", tt.validator.calls, tt.wantCalls)
			}
		})
	}
}
