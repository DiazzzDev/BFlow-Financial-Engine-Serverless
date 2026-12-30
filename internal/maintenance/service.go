package maintenance

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Service coordinates scheduled maintenance operations.
type Service struct {
	repository                Repository
	objectDeleter             ObjectDeleter
	cognitoDeleter            CognitoAccountDeleter
	accountDeletionRepository AccountDeletionRepository
}

// ObjectDeleter removes a single object from receipt storage.
type ObjectDeleter interface {
	Delete(context.Context, string) error
}

// NewService wires repository operations and optional receipt object storage.
func NewService(repository Repository, objectDeleters ...ObjectDeleter) *Service {
	service := &Service{repository: repository}
	if len(objectDeleters) > 0 {
		service.objectDeleter = objectDeleters[0]
	}
	if repository, ok := repository.(AccountDeletionRepository); ok {
		service.accountDeletionRepository = repository
	}
	return service
}

// NewServiceWithAccountDeletion adds the external services required by account deletion.
func NewServiceWithAccountDeletion(repository Repository, objectDeleter ObjectDeleter, cognitoDeleter CognitoAccountDeleter) *Service {
	service := NewService(repository, objectDeleter)
	service.cognitoDeleter = cognitoDeleter
	return service
}

// PurgeExpiredKeys deletes idempotency keys older than the supplied cutoff.
func (service *Service) PurgeExpiredKeys(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := service.repository.PurgeExpiredKeys(ctx, cutoff)
	if err != nil {
		return 0, fmt.Errorf("purge idempotency keys: %w", err)
	}
	return deleted, nil
}

// ExpireWalletInvitations marks overdue pending wallet invitations as expired.
func (service *Service) ExpireWalletInvitations(ctx context.Context, cutoff time.Time) (int64, error) {
	expired, err := service.repository.ExpireWalletInvitations(ctx, cutoff)
	if err != nil {
		return 0, fmt.Errorf("expire wallet invitations: %w", err)
	}
	return expired, nil
}

// PurgeOrphanedFiles removes aged stored files that have no domain references.
func (service *Service) PurgeOrphanedFiles(ctx context.Context, now time.Time) ([]string, error) {
	if service.objectDeleter == nil {
		return nil, fmt.Errorf("purge orphaned files: S3 object deleter is required")
	}
	pendingCutoff := now.UTC().Add(-24 * time.Hour)
	unreferencedCutoff := now.UTC().Add(-7 * 24 * time.Hour)
	removed, err := service.repository.PurgeOrphanedFiles(ctx, pendingCutoff, unreferencedCutoff,
		func(ctx context.Context, file storedFile) error {
			if !trustedStoredFileKey(file.ObjectKey) {
				return fmt.Errorf("stored file %s has an invalid object key", file.ID)
			}
			if err := service.objectDeleter.Delete(ctx, file.ObjectKey); err != nil {
				return fmt.Errorf("delete stored file %s object: %w", file.ID, err)
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("purge orphaned stored files: %w", err)
	}
	return removed, nil
}

func trustedStoredFileKey(key string) bool {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "..") {
		return false
	}
	return strings.HasPrefix(key, "users/") || strings.HasPrefix(key, "tmp/")
}
