package recurring

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Creator is the public type used by this package.
type Creator interface {
	Create(context.Context, idempotency.Transaction, Scheduled, time.Time) error
}

// Service is the public type used by this package.
type Service struct {
	repository    Repository
	creator       Creator
	logger        *slog.Logger
	notifier      effects.Notifier
	failureMailer effects.RecurringFailureMailer
	limits        ExecutionLimits
}

const (
	// DefaultMaxPerInvocation records a package-level value.
	DefaultMaxPerInvocation = 500
	// DefaultDeadlineMargin reserves time for Lambda to return before timeout.
	DefaultDeadlineMargin = 10 * time.Second
)

// ExecutionLimits bounds each Lambda invocation and reserves time to stop
// before the runtime deadline. Remaining due rows are retried on the next tick.
type ExecutionLimits struct {
	MaxPerInvocation int
	DeadlineMargin   time.Duration
}

// DefaultExecutionLimits performs the corresponding operation for this package.
func DefaultExecutionLimits() ExecutionLimits {
	return ExecutionLimits{MaxPerInvocation: DefaultMaxPerInvocation, DeadlineMargin: DefaultDeadlineMargin}
}

// ExecutionLimitsFromEnvironment performs the corresponding operation for this package.
func ExecutionLimitsFromEnvironment() (ExecutionLimits, error) {
	limits := DefaultExecutionLimits()
	if raw := strings.TrimSpace(os.Getenv("RECURRING_MAX_PER_INVOCATION")); raw != "" {
		max, err := strconv.Atoi(raw)
		if err != nil || max < 1 {
			return ExecutionLimits{}, errors.New("RECURRING_MAX_PER_INVOCATION must be a positive integer")
		}
		limits.MaxPerInvocation = max
	}
	if raw := strings.TrimSpace(os.Getenv("RECURRING_DEADLINE_MARGIN")); raw != "" {
		margin, err := time.ParseDuration(raw)
		if err != nil || margin < 0 {
			return ExecutionLimits{}, errors.New("RECURRING_DEADLINE_MARGIN must be a non-negative duration")
		}
		limits.DeadlineMargin = margin
	}
	return limits, nil
}

// NewService constructs a new Service.
func NewService(repository Repository, creator Creator, logger *slog.Logger) *Service {
	return NewServiceWithNotifier(repository, creator, logger, nil)
}

// NewServiceWithNotifier constructs a new ServiceWithNotifier.
func NewServiceWithNotifier(repository Repository, creator Creator, logger *slog.Logger, notifier effects.Notifier) *Service {
	return NewServiceWithEffects(repository, creator, logger, notifier, nil)
}

// NewServiceWithEffects constructs a new ServiceWithEffects.
func NewServiceWithEffects(repository Repository, creator Creator, logger *slog.Logger, notifier effects.Notifier, failureMailer effects.RecurringFailureMailer) *Service {
	return NewServiceWithEffectsAndLimits(repository, creator, logger, notifier, failureMailer, DefaultExecutionLimits())
}

// NewServiceWithEffectsAndLimits constructs a new ServiceWithEffectsAndLimits.
func NewServiceWithEffectsAndLimits(repository Repository, creator Creator, logger *slog.Logger, notifier effects.Notifier, failureMailer effects.RecurringFailureMailer, limits ExecutionLimits) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	defaults := DefaultExecutionLimits()
	if limits.MaxPerInvocation < 1 {
		limits.MaxPerInvocation = defaults.MaxPerInvocation
	}
	if limits.DeadlineMargin < 0 {
		limits.DeadlineMargin = defaults.DeadlineMargin
	}
	return &Service{repository: repository, creator: creator, logger: logger, notifier: notifier, failureMailer: failureMailer, limits: limits}
}

// Run performs the corresponding operation for this package.
func (service *Service) Run(ctx context.Context, today time.Time) error {
	started := time.Now()
	today = dateOnly(today)
	ids, dueCount, err := service.repository.DueIDs(ctx, today, service.limits.MaxPerInvocation)
	if err != nil {
		service.logBatch(ctx, 0, 0, 0, 0, started, "load_failed")
		return err
	}
	processed, failed := 0, 0
	stopReason := "complete"
	for _, id := range ids {
		if processed >= service.limits.MaxPerInvocation {
			stopReason = "limit_reached"
			break
		}
		if service.shouldStop(ctx) {
			stopReason = "deadline_margin"
			break
		}
		if err := service.executeOne(ctx, id, today); err != nil {
			failed++
			service.recordFailure(ctx, id, err)
		}
		processed++
	}
	deferred := dueCount - processed
	if deferred < 0 {
		deferred = 0
	}
	service.logBatch(ctx, dueCount, processed, failed, deferred, started, stopReason)
	return nil
}

func (service *Service) shouldStop(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	deadline, ok := ctx.Deadline()
	return ok && time.Until(deadline) <= service.limits.DeadlineMargin
}

func (service *Service) logBatch(ctx context.Context, due, processed, failed, deferred int, started time.Time, reason string) {
	service.logger.InfoContext(ctx, "recurring batch completed",
		"due", due,
		"processed", processed,
		"failed", failed,
		"deferred", deferred,
		"duration_ms", time.Since(started).Milliseconds(),
		"stop_reason", reason,
	)
}

func (service *Service) executeOne(ctx context.Context, id string, today time.Time) error {
	if service.notifier == nil {
		return service.executeDue(ctx, id, today)
	}
	ctx = effects.WithBeforeCommitNotifier(ctx, service.notifier)
	ctx, batch := effects.WithBatch(ctx)
	err := service.executeDue(ctx, id, today)
	if err != nil {
		return err
	}
	for _, notification := range batch.Drain() {
		if err := service.notifier.Dispatch(ctx, notification); err != nil {
			service.logger.ErrorContext(ctx, "post-commit notification delivery failed", "notification_id", notification.ID, "error", err)
		}
	}
	return nil
}

func (service *Service) executeDue(ctx context.Context, id string, today time.Time) error {
	return service.repository.ExecuteDue(ctx, id, today, func(ctx context.Context, tx idempotency.Transaction, item Scheduled) (ScheduleState, error) {
		if !strings.EqualFold(item.UserStatus, "ACTIVE") {
			message, _ := i18n.Message("user.accountNotActive", normalizedLanguage(item.Language))
			return ScheduleState{}, errors.New(message)
		}
		if item.Type != "EXPENSE" && item.Type != "INCOME" {
			return ScheduleState{}, errors.New("unsupported recurring transaction type")
		}
		if err := service.creator.Create(ctx, tx, item, today); err != nil {
			return ScheduleState{}, err
		}
		return Advance(item.NextDate, today, item.Frequency, item.Interval, item.EndDate)
	})
}

func (service *Service) recordFailure(ctx context.Context, id string, cause error) {
	service.logger.ErrorContext(ctx, "recurring transaction failed", "id", id, "error", cause)
	notification, err := service.repository.RecordFailure(ctx, id, cause.Error(), time.Now().UTC())
	if err != nil {
		service.logger.ErrorContext(ctx, "recurring failure could not be recorded", "id", id, "error", err)
		return
	}
	if notification == nil || service.failureMailer == nil || notification.To == "" {
		return
	}
	message := effects.RecurringFailureEmail{To: notification.To, UserName: notification.UserName,
		TransactionTitle: notification.Title, Amount: notification.Amount, Reason: notification.Reason,
		Attempts: notification.Attempts, Deactivated: notification.Deactivated, Language: notification.Language}
	if err := service.failureMailer.SendRecurringFailure(ctx, message); err != nil {
		service.logger.ErrorContext(ctx, "recurring failure email delivery failed", "id", id, "error", err)
	}
}

func normalizedLanguage(language string) string {
	if strings.EqualFold(language, "en") {
		return "en"
	}
	return "es"
}
