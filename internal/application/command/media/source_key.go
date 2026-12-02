package media

import (
	"errors"

	"go-api/internal/application/messaging"
	domainmedia "go-api/internal/domain/media"
)

var errSourceKeyMismatch = errors.New("source key mismatch")

func validateSourceKey(m *domainmedia.MediaFile, sourceKey string) error {
	if m.StorageKey == nil || sourceKey == "" {
		return nil
	}
	if *m.StorageKey == sourceKey {
		return nil
	}
	return messaging.NonRetryable(errSourceKeyMismatch)
}
