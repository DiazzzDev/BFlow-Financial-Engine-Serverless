package maintenance

import (
	"context"
	"log/slog"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
	locks   *joblock.Store
}

func NewHandler(service *Service, logger *slog.Logger, locks ...*joblock.Store) *Handler {
	handler := &Handler{service: service, logger: logger}
	if len(locks) > 0 {
		handler.locks = locks[0]
	}
	return handler
}

func (handler *Handler) Handle(ctx context.Context, _ events.CloudWatchEvent) error {
	const lockName = "idempotencyCleanup"
	if handler.locks != nil {
		acquired, err := handler.locks.WithLock(ctx, lockName, joblock.InvocationOwner(ctx, lockName), joblock.DefaultLockAtMostFor,
			func(lockCtx context.Context) error { return handler.purge(lockCtx) })
		if err != nil {
			return err
		}
		if !acquired {
			handler.logger.InfoContext(ctx, "scheduled job skipped; lock is held", "job", lockName)
		}
		return nil
	}
	return handler.purge(ctx)
}

func (handler *Handler) purge(ctx context.Context) error {
	deleted, err := handler.service.PurgeExpiredKeys(ctx, time.Now().UTC())
	if err != nil {
		handler.logger.ErrorContext(ctx, "idempotency cleanup failed", "error", err)
		return err
	}
	handler.logger.InfoContext(ctx, "expired idempotency keys removed", "deleted", deleted)
	return nil
}
