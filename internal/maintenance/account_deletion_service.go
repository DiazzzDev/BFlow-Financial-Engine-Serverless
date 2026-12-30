package maintenance

import (
	"context"
	"fmt"
	"time"
)

const accountDeletionGracePeriod = 30 * 24 * time.Hour

// DueAccountDeletions lists accounts whose 30-day waiting period has elapsed.
func (service *Service) DueAccountDeletions(ctx context.Context, cutoff time.Time) ([]AccountDeletionCandidate, error) {
	repository, err := service.accountDeletionRepositoryRequired()
	if err != nil {
		return nil, err
	}
	candidates, err := repository.DueAccountDeletions(ctx, cutoff)
	if err != nil {
		return nil, fmt.Errorf("list due account deletions: %w", err)
	}
	return candidates, nil
}

// PlanAccountDeletion summarizes the account data and external objects affected by deletion.
func (service *Service) PlanAccountDeletion(ctx context.Context, userID string) (AccountDeletionPlan, error) {
	repository, err := service.accountDeletionRepositoryRequired()
	if err != nil {
		return AccountDeletionPlan{}, err
	}
	plan, err := repository.PlanAccountDeletion(ctx, userID)
	if err != nil {
		return AccountDeletionPlan{}, fmt.Errorf("plan account deletion: %w", err)
	}
	return plan, nil
}

// HardDeleteAccount applies the monolith's ordered deletion steps to an eligible account.
func (service *Service) HardDeleteAccount(ctx context.Context, userID string, cutoff time.Time) (bool, error) {
	repository, err := service.accountDeletionRepositoryRequired()
	if err != nil {
		return false, err
	}
	if service.cognitoDeleter == nil {
		return false, fmt.Errorf("cognito account deleter is required")
	}
	deleted, err := repository.HardDeleteAccount(ctx, userID, cutoff, service.deleteReceiptObject, service.cognitoDeleter.DeleteUser)
	if err != nil {
		return false, fmt.Errorf("hard-delete account %s: %w", userID, err)
	}
	return deleted, nil
}

func (service *Service) deleteReceiptObject(ctx context.Context, key string) error {
	if service.objectDeleter == nil {
		return fmt.Errorf("S3 object deleter is required")
	}
	if !trustedStoredFileKey(key) {
		return fmt.Errorf("refuse to delete untrusted receipt key")
	}
	return service.objectDeleter.Delete(ctx, key)
}

func (service *Service) accountDeletionRepositoryRequired() (AccountDeletionRepository, error) {
	if service.accountDeletionRepository == nil {
		return nil, fmt.Errorf("account deletion repository is not configured")
	}
	return service.accountDeletionRepository, nil
}

func accountDeletionCutoff(now time.Time) time.Time {
	return now.UTC().Add(-accountDeletionGracePeriod)
}
