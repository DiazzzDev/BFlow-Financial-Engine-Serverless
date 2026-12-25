package recurring

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type Creator interface {
	Create(context.Context, idempotency.Transaction, Scheduled, time.Time) error
}

type Service struct {
	repository    Repository
	creator       Creator
	logger        *slog.Logger
	notifier      effects.Notifier
	failureMailer effects.RecurringFailureMailer
}

func NewService(repository Repository, creator Creator, logger *slog.Logger) *Service {
	return NewServiceWithNotifier(repository, creator, logger, nil)
}

func NewServiceWithNotifier(repository Repository, creator Creator, logger *slog.Logger, notifier effects.Notifier) *Service {
	return NewServiceWithEffects(repository, creator, logger, notifier, nil)
}

func NewServiceWithEffects(repository Repository, creator Creator, logger *slog.Logger, notifier effects.Notifier, failureMailer effects.RecurringFailureMailer) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repository: repository, creator: creator, logger: logger, notifier: notifier, failureMailer: failureMailer}
}

func (service *Service) Run(ctx context.Context, today time.Time) error {
	today = dateOnly(today)
	ids, err := service.repository.DueIDs(ctx, today)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := service.executeOne(ctx, id, today); err != nil {
			service.recordFailure(ctx, id, err)
		}
	}
	return nil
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
