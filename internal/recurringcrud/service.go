package recurringcrud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Repository stores recurring transaction records and enforces ownership.
type Repository interface {
	ResolveUser(context.Context, string) (string, error)
	ListUser(context.Context, string) ([]response, error)
	ListWallet(context.Context, string, string) ([]response, error)
	Get(context.Context, string, string) (response, error)
	Create(context.Context, string, input, time.Time, bool) (response, error)
	Update(context.Context, string, string, input, time.Time) (response, error)
	Toggle(context.Context, string, string, bool) error
	SetEndDate(context.Context, string, string, *time.Time) error
	Delete(context.Context, string, string) error
}

// Service applies the recurring transaction rules used by the monolith.
type Service interface {
	ResolveUser(context.Context, string) (string, error)
	ListUser(context.Context, string) ([]response, error)
	ListWallet(context.Context, string, string) ([]response, error)
	Get(context.Context, string, string) (response, error)
	Create(context.Context, string, input, time.Time) (response, error)
	Update(context.Context, string, string, input, time.Time) (response, error)
	Toggle(context.Context, string, string, bool) error
	SetEndDate(context.Context, string, string, *time.Time) error
	Delete(context.Context, string, string) error
}

type service struct{ repository Repository }

// NewService creates the recurring transaction application service.
func NewService(repository Repository) Service { return &service{repository: repository} }

func (service *service) ResolveUser(ctx context.Context, subject string) (string, error) {
	return service.repository.ResolveUser(ctx, subject)
}

func (service *service) ListUser(ctx context.Context, userID string) ([]response, error) {
	return service.repository.ListUser(ctx, userID)
}

func (service *service) ListWallet(ctx context.Context, walletID, userID string) ([]response, error) {
	return service.repository.ListWallet(ctx, walletID, userID)
}

func (service *service) Get(ctx context.Context, id, userID string) (response, error) {
	return service.repository.Get(ctx, id, userID)
}

func (service *service) Create(ctx context.Context, userID string, value input, today time.Time) (response, error) {
	if err := validate(value); err != nil {
		return response{}, err
	}
	next, err := firstExecutionDate(value.StartDate, today, value.Frequency, value.Interval)
	if err != nil {
		return response{}, err
	}
	active := value.EndDate == nil || !next.After(*value.EndDate)
	item, err := service.repository.Create(ctx, userID, value, next, active)
	return item, err
}

func (service *service) Update(ctx context.Context, id, userID string, value input, today time.Time) (response, error) {
	if err := validate(value); err != nil {
		return response{}, err
	}
	next, err := firstExecutionDate(value.StartDate, today, value.Frequency, value.Interval)
	if err != nil {
		return response{}, err
	}
	item, err := service.repository.Update(ctx, userID, id, value, next)
	return item, err
}

func (service *service) Toggle(ctx context.Context, id, userID string, active bool) error {
	return service.repository.Toggle(ctx, userID, id, active)
}

func (service *service) SetEndDate(ctx context.Context, id, userID string, endDate *time.Time) error {
	return service.repository.SetEndDate(ctx, userID, id, endDate)
}

func (service *service) Delete(ctx context.Context, id, userID string) error {
	return service.repository.Delete(ctx, userID, id)
}

func mapError(err error, language string) error {
	if err == nil {
		return nil
	}
	var limit planLimitViolation
	if errors.As(err, &limit) {
		return mapPlanLimitError(err, limit, language)
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrCategoryAbsent), errors.Is(err, ErrUserAbsent), errors.Is(err, ErrNoWallet):
		return mapNotFoundError(err, language)
	case errors.Is(err, ErrAccessDenied), errors.Is(err, ErrWalletDenied):
		return mapAccessDeniedError(err, language)
	case errors.Is(err, ErrUserInactive), errors.Is(err, ErrNoSubscription), errors.Is(err, ErrPlanFeature):
		return mapConflictError(err, language)
	case errors.Is(err, ErrEndDateBeforeStart):
		message, _ := i18n.Message("recurring.endDate.beforeStart", language)
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", message, err)
	default:
		var category categoryTypeError
		if errors.As(err, &category) {
			return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", category.message, err)
		}
		return err
	}
}

func mapPlanLimitError(err error, limit planLimitViolation, language string) error {
	messageKey, values := "subscription.plan.featureNotIncluded", []any{limit.featureName}
	if limit.enabled && limit.limit != nil {
		messageKey, values = "subscription.plan.limitReached", []any{*limit.limit, limit.featureName}
	}
	message, messageErr := i18n.Message(messageKey, language)
	if messageErr != nil {
		return fmt.Errorf("resolve recurring plan limit message: %w", messageErr)
	}
	for _, value := range values {
		message = strings.Replace(message, "%s", fmt.Sprint(value), 1)
	}
	return httpx.NewAPIError(http.StatusPaymentRequired, "PLAN_LIMIT_EXCEEDED", message, err)
}

func mapNotFoundError(err error, language string) error {
	messageKey := "recurring.notFound"
	switch {
	case errors.Is(err, ErrCategoryAbsent):
		messageKey = "category.notFound"
	case errors.Is(err, ErrNoWallet):
		messageKey = "noWalletFound"
	}
	message, _ := i18n.Message(messageKey, language)
	if errors.Is(err, ErrUserAbsent) {
		message = "User not found"
	}
	return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, err)
}

func mapAccessDeniedError(err error, language string) error {
	message, messageErr := i18n.Message("wallet.accessDenied", language)
	if messageErr != nil {
		return fmt.Errorf("resolve recurring access error message: %w", messageErr)
	}
	return httpx.NewAPIError(http.StatusForbidden, "WALLET_ACCESS_DENIED", message, err)
}

func mapConflictError(err error, language string) error {
	messageKey := "subscription.plan.noFeatureConfig"
	if errors.Is(err, ErrUserInactive) {
		messageKey = "user.accountNotActive"
	} else if errors.Is(err, ErrNoSubscription) {
		messageKey = "subscription.noActiveSubscription"
	}
	message, _ := i18n.Message(messageKey, language)
	return httpx.NewAPIError(http.StatusConflict, "CONFLICT", message, err)
}
