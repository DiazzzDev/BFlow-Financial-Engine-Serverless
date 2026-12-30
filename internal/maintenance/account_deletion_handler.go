package maintenance

import (
	"context"
	"time"
)

func (handler *Handler) hardDeleteDueAccounts(ctx context.Context, dryRun bool) error {
	started := time.Now()
	cutoff := accountDeletionCutoff(started)
	candidates, err := handler.service.DueAccountDeletions(ctx, cutoff)
	if err != nil {
		handler.logger.ErrorContext(ctx, "account hard-deletion candidate query failed", "dry_run", dryRun, "error", err)
		return err
	}
	if dryRun {
		return handler.logAccountDeletionPlans(ctx, candidates, started)
	}
	return handler.executeAccountDeletions(ctx, candidates, cutoff, started)
}

func (handler *Handler) logAccountDeletionPlans(ctx context.Context, candidates []AccountDeletionCandidate, started time.Time) error {
	failed := 0
	for _, candidate := range candidates {
		plan, err := handler.service.PlanAccountDeletion(ctx, candidate.UserID)
		if err != nil {
			failed++
			handler.logger.ErrorContext(ctx, "account hard-deletion dry-run plan failed", "user_id", candidate.UserID, "error", err)
			continue
		}
		handler.logger.InfoContext(ctx, "account hard-deletion dry-run plan", "dry_run", true, "plan", plan)
	}
	handler.logger.InfoContext(ctx, "account hard-deletion dry-run completed", "due", len(candidates), "failed", failed, "duration_ms", time.Since(started).Milliseconds())
	return nil
}

func (handler *Handler) executeAccountDeletions(ctx context.Context, candidates []AccountDeletionCandidate, cutoff, started time.Time) error {
	processed, failed := 0, 0
	for _, candidate := range candidates {
		deleted, err := handler.service.HardDeleteAccount(ctx, candidate.UserID, cutoff)
		if err != nil {
			failed++
			handler.logger.ErrorContext(ctx, "account hard deletion failed; will retry next run", "user_id", candidate.UserID, "error", err)
			continue
		}
		if deleted {
			processed++
		}
	}
	handler.logger.InfoContext(ctx, "account hard-deletion completed", "dry_run", false, "due", len(candidates),
		"processed", processed, "failed", failed, "duration_ms", time.Since(started).Milliseconds())
	return nil
}
