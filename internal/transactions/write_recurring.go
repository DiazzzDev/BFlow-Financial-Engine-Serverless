package transactions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5"
)

func createRecurring(ctx context.Context, tx idempotency.Transaction, userID, walletID string, categoryID *string, input WriteInput, kind string) (*string, error) {
	if !input.Recurring || strings.EqualFold(input.Source, "recurring") {
		return nil, nil
	}
	frequency, err := requireFrequency(input.RecurrencePattern, input.Language)
	if err != nil {
		return nil, err
	}
	if err := assertRecurringPlan(ctx, tx, userID, input.Language); err != nil {
		return nil, err
	}
	start, _ := time.Parse("2006-01-02", input.Date)
	next := nextRecurringDate(start, frequency, businessToday())
	var id string
	err = tx.QueryRow(ctx, insertRecurringSQL, strings.ToUpper(kind), input.Title, input.Description, input.Amount,
		frequency, next.Format("2006-01-02"), input.Date, walletID, categoryID, userID).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("insert recurring template: %w", err)
	}
	return &id, nil
}

func syncRecurring(ctx context.Context, tx pgx.Tx, stored storedTransaction, userID, walletID string, categoryID *string, input WriteInput, kind string) (*string, error) {
	if !stored.Recurring.Valid || !stored.Recurring.Bool {
		return createRecurring(ctx, tx, userID, walletID, categoryID, input, kind)
	}
	if !input.Recurring {
		if stored.RecurringID.Valid {
			if _, err := tx.Exec(ctx, deactivateRecurringSQL, stored.RecurringID.String, userID); err != nil {
				return nil, fmt.Errorf("deactivate recurring template: %w", err)
			}
		}
		return nil, nil
	}
	if !stored.RecurringID.Valid {
		return createRecurring(ctx, tx, userID, walletID, categoryID, input, kind)
	}
	frequency, err := requireFrequency(input.RecurrencePattern, input.Language)
	if err != nil {
		return nil, err
	}
	var current string
	err = tx.QueryRow(ctx, recurringFrequencySQL, stored.RecurringID.String, userID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return createRecurring(ctx, tx, userID, walletID, categoryID, input, kind)
	}
	if err != nil {
		return nil, fmt.Errorf("load recurring template frequency: %w", err)
	}
	var next string
	if current != frequency {
		start, _ := time.Parse("2006-01-02", input.Date)
		next = nextRecurringDate(start, frequency, businessToday()).Format("2006-01-02")
	}
	if _, err := tx.Exec(ctx, updateRecurringSQL, stored.RecurringID.String, userID, input.Title, input.Description,
		input.Amount, walletID, categoryID, frequency, next); err != nil {
		return nil, fmt.Errorf("synchronize recurring template: %w", err)
	}
	return &stored.RecurringID.String, nil
}

func requireFrequency(value *string, language string) (string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		message, _ := i18n.Message("recurring.recurrencePattern.required", language)
		return "", httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", message, ErrRecurrenceNeeded)
	}
	frequency := strings.ToUpper(strings.TrimSpace(*value))
	if frequency == "DAILY" || frequency == "WEEKLY" || frequency == "MONTHLY" || frequency == "YEARLY" {
		return frequency, nil
	}
	message, _ := i18n.Message("recurring.recurrencePattern.unsupported", language)
	return "", httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", strings.ReplaceAll(message, "{0}", *value), nil)
}

func assertRecurringPlan(ctx context.Context, tx idempotency.Transaction, userID, language string) error {
	var enabled bool
	var limit *int
	var featureName string
	err := tx.QueryRow(ctx, recurringPlanSQL, userID).Scan(&enabled, &limit, &featureName)
	if err != nil {
		return fmt.Errorf("resolve recurring transaction plan: %w", err)
	}
	if !enabled {
		message, _ := i18n.Message("subscription.plan.featureNotIncluded", language)
		return httpx.NewAPIError(http.StatusPaymentRequired, "PLAN_LIMIT_EXCEEDED", strings.ReplaceAll(message, "{0}", featureName), nil)
	}
	if limit == nil {
		return nil
	}
	var count int
	if err := tx.QueryRow(ctx, activeRecurringCountSQL, userID).Scan(&count); err != nil {
		return fmt.Errorf("count active recurring transactions: %w", err)
	}
	if count >= *limit {
		message, _ := i18n.Message("subscription.plan.limitReached", language)
		message = strings.ReplaceAll(message, "{0}", fmt.Sprint(*limit))
		message = strings.ReplaceAll(message, "{1}", featureName)
		return httpx.NewAPIError(http.StatusPaymentRequired, "PLAN_LIMIT_EXCEEDED", message, nil)
	}
	return nil
}

func nextRecurringDate(start time.Time, frequency string, today time.Time) time.Time {
	candidate := advanceRecurring(start, frequency)
	for candidate.Before(today) {
		candidate = advanceRecurring(candidate, frequency)
	}
	return candidate
}

func advanceRecurring(date time.Time, frequency string) time.Time {
	switch frequency {
	case "DAILY":
		return date.AddDate(0, 0, 1)
	case "WEEKLY":
		return date.AddDate(0, 0, 7)
	case "MONTHLY":
		return timex.AddMonthsClamped(date, 1)
	default:
		return timex.AddYearsClamped(date, 1)
	}
}

func businessToday() time.Time {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return time.Now()
	}
	return time.Now().In(location)
}
