package media

import (
	"errors"
	"testing"

	"go-api/internal/application/messaging"
	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

func TestValidateSourceKey(t *testing.T) {
	id := uuid.New()
	stored := "media/" + id.String() + "/source/original.mp4"
	cases := []struct {
		name      string
		storage   *string
		sourceKey string
		wantErr   bool
		nonRetry  bool
	}{
		{name: "matching", storage: &stored, sourceKey: stored},
		{name: "mismatch", storage: &stored, sourceKey: "media/other/source/original.mp4", wantErr: true, nonRetry: true},
		{name: "nil storage", storage: nil, sourceKey: stored},
		{name: "empty source", storage: &stored, sourceKey: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &domainmedia.MediaFile{StorageKey: tc.storage}
			err := validateSourceKey(m, tc.sourceKey)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if tc.nonRetry {
					var nonRetry *messaging.NonRetryableError
					if !errors.As(err, &nonRetry) {
						t.Fatalf("expected non-retryable, got %v", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
