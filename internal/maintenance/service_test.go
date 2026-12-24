package maintenance

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepository struct {
	deleted int64
	err     error
	cutoff  time.Time
}

func (repository *fakeRepository) PurgeExpiredKeys(_ context.Context, cutoff time.Time) (int64, error) {
	repository.cutoff = cutoff
	return repository.deleted, repository.err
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
