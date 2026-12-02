package media

import (
	"context"
	"errors"
	"testing"

	"go-api/internal/application/messaging"
	"go-api/internal/domain/event"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	appclock "go-api/internal/infrastructure/clock"

	"github.com/google/uuid"
)

type keyCheckMediaRepo struct {
	media *domainmedia.MediaFile
}

func (k *keyCheckMediaRepo) WithTransaction(_ context.Context, fn func(context.Context) error) error {
	return fn(context.Background())
}
func (k *keyCheckMediaRepo) Save(context.Context, *domainmedia.MediaFile) error { panic("unused") }
func (k *keyCheckMediaRepo) Update(context.Context, *domainmedia.MediaFile) error {
	return nil
}
func (k *keyCheckMediaRepo) UpdateFromStatuses(_ context.Context, _ *domainmedia.MediaFile, _ []domainmedia.Status) (bool, error) {
	return true, nil
}
func (k *keyCheckMediaRepo) GetByID(context.Context, uuid.UUID) (*domainmedia.MediaFile, error) {
	return k.media, nil
}
func (k *keyCheckMediaRepo) GetByIDForOwner(ctx context.Context, id, _ uuid.UUID) (*domainmedia.MediaFile, error) {
	return k.GetByID(ctx, id)
}
func (k *keyCheckMediaRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*domainmedia.MediaFile, error) {
	return k.GetByID(ctx, id)
}
func (k *keyCheckMediaRepo) Delete(context.Context, uuid.UUID) error { panic("unused") }
func (k *keyCheckMediaRepo) SaveAsset(context.Context, *domainmedia.Asset) error {
	panic("unused")
}
func (k *keyCheckMediaRepo) SaveConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (k *keyCheckMediaRepo) GetConfiguration(context.Context, uuid.UUID) (*domainmedia.Configuration, error) {
	panic("unused")
}
func (k *keyCheckMediaRepo) UpdateConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (k *keyCheckMediaRepo) GetAssetByKind(context.Context, uuid.UUID, string) (*domainmedia.Asset, error) {
	panic("unused")
}
func (k *keyCheckMediaRepo) SaveStep(context.Context, *domainmedia.ProcessingStep) error { return nil }
func (k *keyCheckMediaRepo) UpdateStep(context.Context, *domainmedia.ProcessingStep) error {
	panic("unused")
}
func (k *keyCheckMediaRepo) GetStep(context.Context, uuid.UUID, domainmedia.StepKind) (*domainmedia.ProcessingStep, error) {
	return nil, nil
}
func (k *keyCheckMediaRepo) SaveStepRun(context.Context, *domainmedia.ProcessingStepRun) error {
	return nil
}

type noopOutbox struct{}

func (noopOutbox) StoreEvents(context.Context, []event.DomainEvent) error { return nil }

func (noopOutbox) RelayBatch(context.Context, int, func(port.OutboxMessage) error) error { return nil }

func TestMarkSourceReady_SourceKeyMismatch(t *testing.T) {
	id := uuid.New()
	stored := "media/" + id.String() + "/source/original.mp4"
	m := domainmedia.NewUpload(appclock.RealClock{}, uuid.New(), "f.mp4", 0)
	m.ID = id
	m.StorageKey = &stored
	h := NewMarkSourceReadyHandler(&keyCheckMediaRepo{media: m}, noopOutbox{}, appclock.RealClock{})
	err := h.Handle(context.Background(), MarkSourceReadyCommand{
		MediaID:   id,
		SourceKey: "media/other/source/original.mp4",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var nonRetry *messaging.NonRetryableError
	if !errors.As(err, &nonRetry) {
		t.Fatalf("expected non-retryable, got %v", err)
	}
}
