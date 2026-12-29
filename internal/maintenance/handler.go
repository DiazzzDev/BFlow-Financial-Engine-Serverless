package maintenance

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
	locks   *joblock.Store
}

func NewHandler(service *Service, logger *slog.Logger, locks ...*joblock.Store) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service, logger: logger}
	if len(locks) > 0 {
		handler.locks = locks[0]
	}
	return handler
}

// Handle dispatches a single EventBridge maintenance job under its shared lock.
func (handler *Handler) Handle(ctx context.Context, event events.CloudWatchEvent) error {
	var detail struct {
		Job string `json:"job"`
	}
	if err := json.Unmarshal(event.Detail, &detail); err != nil {
		return fmt.Errorf("decode maintenance job event detail: %w", err)
	}
	switch detail.Job {
	case "idempotency-cleanup":
		return handler.withLock(ctx, "idempotencyCleanup", handler.purge)
	case "wallet-invitation-cleanup":
		return handler.withLock(ctx, "walletInvitationCleanup", handler.expireInvitations)
	case "stored-file-cleanup":
		return handler.withLock(ctx, "storedFileCleanup", handler.purgeStoredFiles)
	default:
		return fmt.Errorf("unknown maintenance job %q", detail.Job)
	}
}

func (handler *Handler) withLock(ctx context.Context, lockName string, run func(context.Context) error) error {
	if handler.locks == nil {
		return run(ctx)
	}
	acquired, err := handler.locks.WithLock(ctx, lockName, joblock.InvocationOwner(ctx, lockName), joblock.DefaultLockAtMostFor, run)
	if err != nil {
		return err
	}
	if !acquired {
		handler.logger.InfoContext(ctx, "scheduled job skipped; lock is held", "job", lockName)
	}
	return nil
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

func (handler *Handler) expireInvitations(ctx context.Context) error {
	const lockName = "walletInvitationCleanup"
	expired, err := handler.service.ExpireWalletInvitations(ctx, time.Now().UTC())
	if err != nil {
		handler.logger.ErrorContext(ctx, "wallet invitation cleanup failed", "job", lockName, "error", err)
		return err
	}
	handler.logger.InfoContext(ctx, "overdue wallet invitations expired", "job", lockName, "expired", expired)
	return nil
}

func (handler *Handler) purgeStoredFiles(ctx context.Context) error {
	const lockName = "storedFileCleanup"
	removed, err := handler.service.PurgeOrphanedFiles(ctx, time.Now().UTC())
	if err != nil {
		handler.logger.ErrorContext(ctx, "stored file cleanup failed", "job", lockName, "error", err)
		return err
	}
	handler.logger.InfoContext(ctx, "orphaned stored files removed",
		"job", lockName, "deleted", len(removed), "file_ids", removed)
	return nil
}
