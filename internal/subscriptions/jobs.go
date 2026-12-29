package subscriptions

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
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// ReminderCandidate identifies a due subscription and its reminder details.
type ReminderCandidate struct {
	UserID, SubscriptionID, PlanID         string
	BillingPeriod, PlanName, BillingAmount string
	CheckoutURL                            string
	NextBillingAt                          time.Time
}

// ReminderMessage is the per-subscription SQS work item.
type ReminderMessage struct {
	JobName        string `json:"job_name"`
	UserID         string `json:"user_id"`
	SubscriptionID string `json:"subscription_id"`
	LogicalRunID   string `json:"logical_run_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

// JobsRepository reads and records subscription maintenance work.
type JobsRepository interface {
	FlagOverdue(context.Context, time.Time) (int64, error)
	ReconcilePending(context.Context, time.Time, time.Time) (int64, error)
	ReminderCandidates(context.Context, time.Time, time.Time, string) ([]ReminderCandidate, error)
	QueueReminder(context.Context, ReminderCandidate, string) (ReminderMessage, bool, error)
}

// ReminderQueue sends per-subscription reminder messages.
type ReminderQueue interface {
	Send(context.Context, ReminderMessage) error
}

// JobHandler runs the subscription maintenance schedules.
type JobHandler struct {
	repository JobsRepository
	queue      ReminderQueue
	locks      *joblock.Store
	logger     *slog.Logger
	now        func() time.Time
}

// NewJobHandler creates the subscription schedule handler.
func NewJobHandler(repository JobsRepository, queue ReminderQueue, locks *joblock.Store, logger *slog.Logger) *JobHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &JobHandler{repository: repository, queue: queue, locks: locks, logger: logger, now: time.Now}
}

// Handle validates and dispatches a scheduled subscription job.
func (handler *JobHandler) Handle(ctx context.Context, event events.CloudWatchEvent) error {
	var detail struct {
		Job string `json:"job"`
	}
	if err := json.Unmarshal(event.Detail, &detail); err != nil {
		return fmt.Errorf("decode subscription job event: %w", err)
	}
	name := ""
	var run func(context.Context) error
	switch detail.Job {
	case "flag-overdue-subscriptions":
		name = "flagOverdueSubscriptions"
		run = handler.flagOverdue
	case "send-renewal-reminders":
		name = "sendRenewalReminders"
		run = handler.sendRenewalReminders
	case "reconcile-pending-subscriptions":
		name = "reconcilePendingSubscriptions"
		run = handler.reconcilePending
	default:
		return fmt.Errorf("unknown subscription job %q", detail.Job)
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

func (handler *JobHandler) flagOverdue(ctx context.Context) error {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return err
	}
	local := handler.now().In(location)
	threshold := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location).UTC()
	count, err := handler.repository.FlagOverdue(ctx, threshold)
	if err != nil {
		return fmt.Errorf("flag overdue subscriptions: %w", err)
	}
	handler.logger.InfoContext(ctx, "overdue subscriptions processed", "job", "flagOverdueSubscriptions", "due", count, "processed", count)
	return nil
}

func (handler *JobHandler) reconcilePending(ctx context.Context) error {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return err
	}
	now := handler.now()
	local := now.In(location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	count, err := handler.repository.ReconcilePending(ctx, now.Add(-5*time.Minute), today)
	if err != nil {
		return fmt.Errorf("reconcile pending subscriptions: %w", err)
	}
	handler.logger.InfoContext(ctx, "pending subscriptions reconciled", "job", "reconcilePendingSubscriptions", "due", count, "processed", count)
	return nil
}

func (handler *JobHandler) sendRenewalReminders(ctx context.Context) error {
	if handler.queue == nil {
		return fmt.Errorf("renewal reminder queue is required")
	}
	now := handler.now()
	runID := now.UTC().Format(time.RFC3339Nano)
	queued := int64(0)
	var failures int64
	for _, window := range []struct {
		period string
		days   int
	}{{period: "YEARLY", days: 14}, {period: "MONTHLY", days: 3}} {
		candidates, err := handler.repository.ReminderCandidates(ctx, now, now.Add(time.Duration(window.days)*24*time.Hour), window.period)
		if err != nil {
			return fmt.Errorf("query %s renewal reminders: %w", window.period, err)
		}
		for _, candidate := range candidates {
			message, shouldSend, err := handler.repository.QueueReminder(ctx, candidate, runID)
			if err != nil {
				return fmt.Errorf("register renewal reminder for subscription %s: %w", candidate.SubscriptionID, err)
			}
			if !shouldSend {
				continue
			}
			if err := handler.queue.Send(ctx, message); err != nil {
				failures++
				handler.logger.ErrorContext(ctx, "renewal reminder enqueue failed", "job", "sendRenewalReminders", "subscription_id", candidate.SubscriptionID, "error", err)
				continue
			}
			queued++
		}
	}
	handler.logger.InfoContext(ctx, "renewal reminder fan-out completed", "job", "sendRenewalReminders", "due", queued+failures, "queued", queued, "failed", failures, "duration_ms", handler.now().Sub(now).Milliseconds())
	if failures > 0 {
		return fmt.Errorf("%d renewal reminder messages could not be queued", failures)
	}
	return nil
}

func reminderKey(candidate ReminderCandidate) string {
	sum := sha256.Sum256([]byte("subscription-renewal|" + candidate.UserID + "|" + candidate.SubscriptionID + "|" + candidate.NextBillingAt.UTC().Format(time.RFC3339Nano)))
	return "subscription-renewal:" + hex.EncodeToString(sum[:])
}
