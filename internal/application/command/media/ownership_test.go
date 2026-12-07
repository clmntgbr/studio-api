package media

import (
	"context"
	"errors"
	"testing"

	domainmedia "go-api/internal/domain/media"

	"github.com/google/uuid"
)

type ownershipMediaRepo struct {
	file *domainmedia.MediaFile
}

func (r *ownershipMediaRepo) WithTransaction(context.Context, func(context.Context) error) error {
	panic("unused")
}
func (r *ownershipMediaRepo) Save(context.Context, *domainmedia.MediaFile) error {
	panic("unused")
}
func (r *ownershipMediaRepo) Update(context.Context, *domainmedia.MediaFile) error {
	panic("unused")
}
func (r *ownershipMediaRepo) UpdateFromStatuses(context.Context, *domainmedia.MediaFile, []domainmedia.Status) (bool, error) {
	panic("unused")
}
func (r *ownershipMediaRepo) GetByIDForOwner(_ context.Context, id, ownerUserID uuid.UUID) (*domainmedia.MediaFile, error) {
	if r.file == nil || r.file.ID != id || r.file.OwnerUserID != ownerUserID {
		return nil, nil
	}
	return r.file, nil
}
func (r *ownershipMediaRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*domainmedia.MediaFile, error) {
	return r.GetByID(ctx, id)
}
func (r *ownershipMediaRepo) GetByID(_ context.Context, id uuid.UUID) (*domainmedia.MediaFile, error) {
	if r.file == nil || r.file.ID != id {
		return nil, nil
	}
	return r.file, nil
}
func (r *ownershipMediaRepo) Delete(context.Context, uuid.UUID) error { panic("unused") }
func (r *ownershipMediaRepo) SaveAsset(context.Context, *domainmedia.Asset) error {
	panic("unused")
}
func (r *ownershipMediaRepo) SaveConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (r *ownershipMediaRepo) GetConfiguration(context.Context, uuid.UUID) (*domainmedia.Configuration, error) {
	panic("unused")
}
func (r *ownershipMediaRepo) UpdateConfiguration(context.Context, *domainmedia.Configuration) error {
	panic("unused")
}
func (r *ownershipMediaRepo) GetAssetByKind(context.Context, uuid.UUID, string) (*domainmedia.Asset, error) {
	panic("unused")
}
func (r *ownershipMediaRepo) SaveStep(context.Context, *domainmedia.ProcessingStep) error {
	panic("unused")
}
func (r *ownershipMediaRepo) UpdateStep(context.Context, *domainmedia.ProcessingStep) error {
	panic("unused")
}
func (r *ownershipMediaRepo) GetStep(context.Context, uuid.UUID, domainmedia.StepKind) (*domainmedia.ProcessingStep, error) {
	panic("unused")
}
func (r *ownershipMediaRepo) SaveStepRun(context.Context, *domainmedia.ProcessingStepRun) error {
	panic("unused")
}

func TestLoadMedia_WorkerPathUsesGetByID(t *testing.T) {
	owner := uuid.New()
	id := uuid.New()
	repo := &ownershipMediaRepo{file: &domainmedia.MediaFile{ID: id, OwnerUserID: owner}}
	m, err := LoadMedia(context.Background(), repo, id, uuid.Nil)
	if err != nil || m == nil || m.ID != id {
		t.Fatalf("m=%v err=%v", m, err)
	}
}

func TestLoadMedia_UserPathRequiresOwner(t *testing.T) {
	owner := uuid.New()
	id := uuid.New()
	repo := &ownershipMediaRepo{file: &domainmedia.MediaFile{ID: id, OwnerUserID: owner}}
	_, err := LoadMedia(context.Background(), repo, id, uuid.New())
	if !errors.Is(err, domainmedia.ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
	m, err := LoadMedia(context.Background(), repo, id, owner)
	if err != nil || m == nil {
		t.Fatalf("owned load failed: %v", err)
	}
}
