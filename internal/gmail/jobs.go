package gmail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
)

// JobHandler runs the scheduled Gmail auto-sync and OAuth state cleanup jobs.
type JobHandler struct {
	repository Repository
	locks      *joblock.Store
	queue      AutoSyncQueue
	logger     *slog.Logger
	now        func() time.Time
}

// NewJobHandler creates the two scheduled Gmail jobs.
func NewJobHandler(repository Repository, locks *joblock.Store, queue AutoSyncQueue, logger *slog.Logger) *JobHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &JobHandler{repository: repository, locks: locks, queue: queue, logger: logger, now: time.Now}
}

// Handle runs the Gmail maintenance job identified by the EventBridge event.
func (handler *JobHandler) Handle(ctx context.Context, event events.CloudWatchEvent) error {
	var detail struct {
		Job string `json:"job"`
	}
	if err := json.Unmarshal(event.Detail, &detail); err != nil {
		return fmt.Errorf("decode gmail job event: %w", err)
	}
	var name string
	var run func(context.Context) error
	switch detail.Job {
	case "gmail-auto-sync":
		name = "gmailAutoSync"
		runID := event.ID
		if runID == "" {
			runID = event.Time.UTC().Format(time.RFC3339Nano)
			if event.Time.IsZero() {
				runID = handler.now().UTC().Format(time.RFC3339Nano)
			}
		}
		if len(runID) > 64 {
			digest := sha256.Sum256([]byte(runID))
			runID = hex.EncodeToString(digest[:])
		}
		run = func(ctx context.Context) error { return handler.autoSync(ctx, runID) }
	case "gmail-oauth-state-cleanup":
		name = "gmailOAuthStateCleanup"
		run = handler.cleanupStates
	default:
		return fmt.Errorf("unknown gmail job %q", detail.Job)
	}
	acquired, err := handler.locks.WithLock(ctx, name, joblock.InvocationOwner(ctx, name), joblock.DefaultLockAtMostFor, run)
	if err != nil {
		return err
	}
	if !acquired {
		handler.logger.InfoContext(ctx, "scheduled job skipped; shared lock held", "job", name)
	}
	return nil
}

func (handler *JobHandler) autoSync(ctx context.Context, runID string) error {
	started := handler.now()
	accounts, err := handler.repository.FindConnectedAccounts(ctx)
	if err != nil {
		return fmt.Errorf("query connected gmail accounts: %w", err)
	}
	var queued, skipped int
	for _, account := range accounts {
		message, shouldQueue, err := handler.repository.QueueAutoSync(ctx, account, runID)
		if err != nil {
			handler.logger.ErrorContext(ctx, "scheduled gmail auto-sync fan-out failed", "job", "gmailAutoSync", "user_id", account.UserID, "error_type", fmt.Sprintf("%T", err))
			return err
		}
		if !shouldQueue {
			skipped++
			continue
		}
		if handler.queue == nil {
			return fmt.Errorf("gmail auto-sync queue is not configured")
		}
		if err := handler.queue.SendAutoSync(ctx, message); err != nil {
			handler.logger.ErrorContext(ctx, "scheduled gmail auto-sync message send failed", "job", "gmailAutoSync", "user_id", account.UserID, "error_type", fmt.Sprintf("%T", err))
			return err
		}
		queued++
	}
	handler.logger.InfoContext(ctx, "scheduled gmail auto-sync fan-out completed", "job", "gmailAutoSync", "logical_run_id", runID, "due", len(accounts), "processed", queued, "skipped", skipped, "failed", 0, "duration_ms", handler.now().Sub(started).Milliseconds())
	return nil
}

func (handler *JobHandler) cleanupStates(ctx context.Context) error {
	started := handler.now()
	deleted, err := handler.repository.DeleteExpiredOAuthStates(ctx, handler.now())
	if err != nil {
		return fmt.Errorf("delete expired gmail OAuth states: %w", err)
	}
	handler.logger.InfoContext(ctx, "expired gmail OAuth states cleaned", "job", "gmailOAuthStateCleanup", "due", deleted, "processed", deleted, "failed", 0, "duration_ms", handler.now().Sub(started).Milliseconds())
	return nil
}
