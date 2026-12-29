package maintenance

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

type fakeRepository struct {
	deleted            int64
	err                error
	cutoff             time.Time
	expired            int64
	expireErr          error
	expireCutoff       time.Time
	files              []storedFile
	removedFileIDs     []string
	pendingCutoff      time.Time
	unreferencedCutoff time.Time
	filesErr           error
}

func (repository *fakeRepository) PurgeExpiredKeys(_ context.Context, cutoff time.Time) (int64, error) {
	repository.cutoff = cutoff
	return repository.deleted, repository.err
}

func (repository *fakeRepository) ExpireWalletInvitations(_ context.Context, cutoff time.Time) (int64, error) {
	repository.expireCutoff = cutoff
	return repository.expired, repository.expireErr
}

func (repository *fakeRepository) PurgeOrphanedFiles(ctx context.Context, pendingCutoff, unreferencedCutoff time.Time, deleteObject func(context.Context, storedFile) error) ([]string, error) {
	repository.pendingCutoff, repository.unreferencedCutoff = pendingCutoff, unreferencedCutoff
	if repository.filesErr != nil {
		return nil, repository.filesErr
	}
	for _, file := range repository.files {
		if err := deleteObject(ctx, file); err != nil {
			return nil, err
		}
		repository.removedFileIDs = append(repository.removedFileIDs, file.ID)
	}
	return repository.removedFileIDs, nil
}

type fakeObjectDeleter struct {
	keys []string
	err  error
}

func (deleter *fakeObjectDeleter) Delete(_ context.Context, key string) error {
	deleter.keys = append(deleter.keys, key)
	return deleter.err
}

func TestPurgeExpiredKeys(t *testing.T) {
	cutoff := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	marker := errors.New("database failure")
	tests := []struct {
		name        string
		repository  fakeRepository
		wantDeleted int64
		wantErr     error
	}{
		{name: "reports deleted keys", repository: fakeRepository{deleted: 3}, wantDeleted: 3},
		{name: "wraps repository error", repository: fakeRepository{err: marker}, wantErr: marker},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &test.repository
			deleted, err := NewService(repository).PurgeExpiredKeys(context.Background(), cutoff)
			if !errors.Is(err, test.wantErr) || deleted != test.wantDeleted {
				t.Fatalf("PurgeExpiredKeys() = (%d, %v), want (%d, %v)", deleted, err, test.wantDeleted, test.wantErr)
			}
			if !repository.cutoff.Equal(cutoff) {
				t.Fatalf("cutoff = %s, want %s", repository.cutoff, cutoff)
			}
		})
	}
}

func TestExpireWalletInvitationsUsesMonolithCutoff(t *testing.T) {
	cutoff := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	repository := &fakeRepository{expired: 2}
	expired, err := NewService(repository).ExpireWalletInvitations(context.Background(), cutoff)
	if err != nil || expired != 2 {
		t.Fatalf("ExpireWalletInvitations() = (%d, %v), want (2, nil)", expired, err)
	}
	if !repository.expireCutoff.Equal(cutoff) {
		t.Fatalf("cutoff = %s, want %s", repository.expireCutoff, cutoff)
	}
}

func TestPurgeOrphanedFilesUsesMonolithRetentionAndTrustedKeys(t *testing.T) {
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.FixedZone("test", 2*60*60))
	repository := &fakeRepository{files: []storedFile{
		{ID: "file-users", UserID: "user-1", ObjectKey: "users/user-1/old.pdf"},
		{ID: "file-tmp", UserID: "user-1", ObjectKey: "tmp/file-2.pdf"},
	}}
	deleter := &fakeObjectDeleter{}
	ids, err := NewService(repository, deleter).PurgeOrphanedFiles(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	wantPending := now.UTC().Add(-24 * time.Hour)
	wantUnreferenced := now.UTC().Add(-7 * 24 * time.Hour)
	if !repository.pendingCutoff.Equal(wantPending) || !repository.unreferencedCutoff.Equal(wantUnreferenced) {
		t.Fatalf("cutoffs = %s / %s, want %s / %s", repository.pendingCutoff, repository.unreferencedCutoff, wantPending, wantUnreferenced)
	}
	if fmt.Sprint(ids) != "[file-users file-tmp]" || fmt.Sprint(deleter.keys) != "[users/user-1/old.pdf tmp/file-2.pdf]" {
		t.Fatalf("removed IDs/keys = %v / %v", ids, deleter.keys)
	}
}

func TestPurgeOrphanedFilesRejectsUntrustedKeys(t *testing.T) {
	repository := &fakeRepository{files: []storedFile{{ID: "file-1", ObjectKey: "../other-account/object"}}}
	deleter := &fakeObjectDeleter{}
	if _, err := NewService(repository, deleter).PurgeOrphanedFiles(context.Background(), time.Now()); err == nil {
		t.Fatal("PurgeOrphanedFiles() accepted an untrusted S3 key")
	}
	if len(deleter.keys) != 0 {
		t.Fatalf("deleter was called for invalid key: %v", deleter.keys)
	}
}
