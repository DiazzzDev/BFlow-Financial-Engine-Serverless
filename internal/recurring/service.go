package recurring

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type Creator interface {
	Create(context.Context, idempotency.Transaction, Scheduled, time.Time) error
}

type Service struct {
	repository Repository
	creator    Creator
	logger     *slog.Logger
}

func NewService(repository Repository, creator Creator, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repository: repository, creator: creator, logger: logger}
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
	if err := service.repository.RecordFailure(ctx, id, cause.Error(), time.Now().UTC()); err != nil {
		service.logger.ErrorContext(ctx, "recurring failure could not be recorded", "id", id, "error", err)
	}
}

func normalizedLanguage(language string) string {
	if strings.EqualFold(language, "en") {
		return "en"
	}
	return "es"
}
