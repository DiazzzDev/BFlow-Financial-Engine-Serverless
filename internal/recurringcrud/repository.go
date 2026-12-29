package recurringcrud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct {
	database database
	beginner pg.Beginner
}

// NewRepository creates the PostgreSQL repository for recurring transactions.
func NewRepository(db database, beginner pg.Beginner) Repository {
	return &postgresRepository{database: db, beginner: beginner}
}

func (repository *postgresRepository) ResolveUser(ctx context.Context, subject string) (string, error) {
	var userID string
	err := repository.database.QueryRow(ctx, resolveUserSQL, subject).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUserAbsent
	}
	if err != nil {
		return "", fmt.Errorf("resolve recurring user: %w", err)
	}
	return userID, nil
}

func (repository *postgresRepository) ListUser(ctx context.Context, userID string) ([]response, error) {
	return queryResponses(ctx, repository.database, listUserSQL, userID)
}

func (repository *postgresRepository) ListWallet(ctx context.Context, walletID, userID string) ([]response, error) {
	var exists bool
	if err := repository.database.QueryRow(ctx, walletMembershipSQL, walletID, userID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check recurring wallet access: %w", err)
	}
	if !exists {
		return nil, ErrWalletDenied
	}
	return queryResponses(ctx, repository.database, listWalletSQL, walletID)
}

func (repository *postgresRepository) Get(ctx context.Context, id, userID string) (response, error) {
	item, err := loadRecurring(ctx, repository.database, id)
	if err != nil {
		return response{}, err
	}
	if item.UserID != userID {
		return response{}, ErrAccessDenied
	}
	return item.response, nil
}

func (repository *postgresRepository) Create(ctx context.Context, userID string, value input, next time.Time, active bool) (result response, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		if err := requireActiveUser(ctx, tx, userID); err != nil {
			return err
		}
		feature, err := loadRecurringFeature(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !feature.enabled {
			return planLimitViolation{featureName: feature.name}
		}
		var activeCount int
		if err := tx.QueryRow(ctx, activeRecurringCountSQL, userID).Scan(&activeCount); err != nil {
			return fmt.Errorf("count active recurring transactions: %w", err)
		}
		if feature.limit != nil && activeCount >= *feature.limit {
			return planLimitViolation{featureName: feature.name, enabled: true, limit: feature.limit}
		}
		walletID, err := resolveWallet(ctx, tx, userID, value.WalletID)
		if err != nil {
			return err
		}
		if err := validateCategory(ctx, tx, value.CategoryID, value.Type, value.Language); err != nil {
			return err
		}
		var id string
		var endDate any
		if value.EndDate != nil {
			endDate = value.EndDate.Format("2006-01-02")
		}
		if err := tx.QueryRow(ctx, insertRecurringSQL, value.Type, value.Title, value.Description,
			string(value.Amount), value.Frequency, value.Interval, next.Format("2006-01-02"),
			value.StartDate.Format("2006-01-02"), endDate, active, walletID,
			nullableString(value.CategoryID), userID).Scan(&id); err != nil {
			return fmt.Errorf("insert recurring transaction: %w", err)
		}
		result, err = loadResponse(ctx, tx, id)
		return err
	})
	return result, err
}

func (repository *postgresRepository) Update(ctx context.Context, userID, id string, value input, next time.Time) (result response, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		current, err := loadRecurring(ctx, tx, id)
		if err != nil {
			return err
		}
		if current.UserID != userID {
			return ErrAccessDenied
		}
		walletID, err := resolveWallet(ctx, tx, userID, value.WalletID)
		if err != nil {
			return err
		}
		if err := validateCategory(ctx, tx, value.CategoryID, value.Type, value.Language); err != nil {
			return err
		}
		scheduleChanged := current.Frequency != value.Frequency || current.IntervalValue != value.Interval || current.StartDate != value.StartDate.Format("2006-01-02")
		if !scheduleChanged {
			next, err = time.Parse("2006-01-02", current.NextExecutionDate)
			if err != nil {
				return fmt.Errorf("parse stored recurring next date: %w", err)
			}
		}
		endDate := any(nil)
		if value.EndDate != nil {
			endDate = value.EndDate.Format("2006-01-02")
		}
		if _, err := tx.Exec(ctx, updateRecurringSQL, id, userID, value.Title, value.Description,
			string(value.Amount), walletID, nullableString(value.CategoryID), value.Type, value.Frequency,
			value.Interval, value.StartDate.Format("2006-01-02"), endDate,
			scheduleChanged, next.Format("2006-01-02")); err != nil {
			return fmt.Errorf("update recurring transaction: %w", err)
		}
		result, err = loadResponse(ctx, tx, id)
		return err
	})
	return result, err
}

func (repository *postgresRepository) Toggle(ctx context.Context, userID, id string, active bool) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		item, err := loadRecurring(ctx, tx, id)
		if err != nil {
			return err
		}
		if item.UserID != userID {
			return ErrAccessDenied
		}
		if _, err := tx.Exec(ctx, toggleRecurringSQL, id, active); err != nil {
			return fmt.Errorf("toggle recurring transaction: %w", err)
		}
		return nil
	})
}

func (repository *postgresRepository) SetEndDate(ctx context.Context, userID, id string, endDate *time.Time) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		item, err := loadRecurring(ctx, tx, id)
		if err != nil {
			return err
		}
		if item.UserID != userID {
			return ErrAccessDenied
		}
		if endDate != nil && dateOnly(*endDate).Format("2006-01-02") < item.StartDate {
			return ErrEndDateBeforeStart
		}
		var value any
		if endDate != nil {
			value = dateOnly(*endDate).Format("2006-01-02")
		}
		if _, err := tx.Exec(ctx, updateRecurringEndDateSQL, id, value); err != nil {
			return fmt.Errorf("update recurring end date: %w", err)
		}
		return nil
	})
}

func (repository *postgresRepository) Delete(ctx context.Context, userID, id string) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		item, err := loadRecurring(ctx, tx, id)
		if err != nil {
			return err
		}
		if item.UserID != userID {
			return ErrAccessDenied
		}
		if _, err := tx.Exec(ctx, deleteRecurringSQL, id); err != nil {
			return fmt.Errorf("delete recurring transaction: %w", err)
		}
		return nil
	})
}

func requireActiveUser(ctx context.Context, tx pgx.Tx, userID string) error {
	var status string
	err := tx.QueryRow(ctx, activeUserStatusSQL, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserAbsent
	}
	if err != nil {
		return fmt.Errorf("load recurring user status: %w", err)
	}
	if status != "ACTIVE" {
		return ErrUserInactive
	}
	return nil
}

type recurringFeature struct {
	name    string
	enabled bool
	limit   *int
}

func loadRecurringFeature(ctx context.Context, tx pgx.Tx, userID string) (recurringFeature, error) {
	var planID, planCode string
	err := tx.QueryRow(ctx, currentSubscriptionSQL, userID).Scan(&planID, &planCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return recurringFeature{}, ErrNoSubscription
	}
	if err != nil {
		return recurringFeature{}, fmt.Errorf("load recurring subscription: %w", err)
	}
	var feature recurringFeature
	var limit pgtype.Int4
	err = tx.QueryRow(ctx, recurringFeatureSQL, planID).Scan(&feature.enabled, &limit, &feature.name)
	if errors.Is(err, pgx.ErrNoRows) {
		return recurringFeature{}, fmt.Errorf("%w for plan %s", ErrPlanFeature, planCode)
	}
	if err != nil {
		return recurringFeature{}, fmt.Errorf("load recurring plan feature: %w", err)
	}
	if limit.Valid {
		value := int(limit.Int32)
		feature.limit = &value
	}
	return feature, nil
}

func resolveWallet(ctx context.Context, tx pgx.Tx, userID string, requested *string) (string, error) {
	if requested == nil {
		var walletID string
		err := tx.QueryRow(ctx, defaultWalletSQL, userID).Scan(&walletID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNoWallet
		}
		if err != nil {
			return "", fmt.Errorf("resolve default recurring wallet: %w", err)
		}
		return walletID, nil
	}
	var walletID string
	err := tx.QueryRow(ctx, explicitWalletSQL, *requested, userID).Scan(&walletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrWalletDenied
	}
	if err != nil {
		return "", fmt.Errorf("resolve recurring wallet: %w", err)
	}
	return walletID, nil
}

func validateCategory(ctx context.Context, tx pgx.Tx, categoryID *string, kind, language string) error {
	if categoryID == nil {
		return nil
	}
	var actual string
	err := tx.QueryRow(ctx, categoryTypeSQL, *categoryID).Scan(&actual)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCategoryAbsent
	}
	if err != nil {
		return fmt.Errorf("load recurring category: %w", err)
	}
	if actual != kind {
		message, messageErr := i18n.Message("category.invalidType."+strings.ToLower(kind), language)
		if messageErr != nil {
			return fmt.Errorf("resolve recurring category type message: %w", messageErr)
		}
		return categoryTypeError{message: fmt.Sprintf(message, actual)}
	}
	return nil
}
