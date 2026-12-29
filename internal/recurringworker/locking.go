package recurringworker

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	"github.com/jackc/pgx/v5/pgxpool"
)

func withRecurringLock(pool *pgxpool.Pool, logger *slog.Logger, worker EventHandler) EventHandler {
	locks := joblock.New(pool)
	return func(ctx context.Context, event events.CloudWatchEvent) error {
		const lockName = "recurringTransactions"
		acquired, err := locks.WithLock(ctx, lockName, joblock.InvocationOwner(ctx, lockName), joblock.DefaultLockAtMostFor,
			func(lockCtx context.Context) error { return worker(lockCtx, event) })
		if err != nil {
			return err
		}
		if !acquired {
			logger.InfoContext(ctx, "scheduled job skipped; lock is held", "job", lockName)
		}
		return nil
	}
}
