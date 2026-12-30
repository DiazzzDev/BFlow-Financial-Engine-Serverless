package recurring

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// ExecuteOperation is the public type used by this package.
type ExecuteOperation func(context.Context, idempotency.Transaction, Scheduled) (ScheduleState, error)

// Repository is the public type used by this package.
type Repository interface {
	DueIDs(context.Context, time.Time, int) ([]string, int, error)
	ExecuteDue(context.Context, string, time.Time, ExecuteOperation) error
	RecordFailure(context.Context, string, string, time.Time) (*FailureNotification, error)
}

type queryDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct {
	database queryDatabase
	beginner pg.Beginner
}

// NewRepository constructs a new Repository.
func NewRepository(database queryDatabase, beginner pg.Beginner) Repository {
	return &postgresRepository{database: database, beginner: beginner}
}

func (repository *postgresRepository) DueIDs(ctx context.Context, today time.Time, limit int) ([]string, int, error) {
	rows, err := repository.database.Query(ctx, dueIDsSQL, dateOnly(today), limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list due recurring transactions: %w", err)
	}
	defer rows.Close()
	ids := make([]string, 0)
	dueCount := 0
	for rows.Next() {
		var id string
		var count int64
		if err := rows.Scan(&id, &count); err != nil {
			return nil, 0, fmt.Errorf("scan due recurring transaction ID: %w", err)
		}
		dueCount = int(count)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read due recurring transactions: %w", err)
	}
	return ids, dueCount, nil
}

func (repository *postgresRepository) ExecuteDue(ctx context.Context, id string, today time.Time, operation ExecuteOperation) error {
	var operationErr error
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		item, err := loadDue(ctx, tx, id, today)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		state, runErr := operation(ctx, tx, item)
		if runErr != nil {
			operationErr = runErr
			return runErr
		}
		if _, err := tx.Exec(ctx, advanceSQL, item.ID, state.NextDate, state.Active); err != nil {
			return fmt.Errorf("advance recurring transaction %s: %w", id, err)
		}
		return nil
	})
	if operationErr != nil {
		return operationErr
	}
	return err
}

func loadDue(ctx context.Context, tx pgx.Tx, id string, today time.Time) (Scheduled, error) {
	var item Scheduled
	var description, categoryID pgtype.Text
	var endDate pgtype.Date
	err := tx.QueryRow(ctx, lockDueSQL, id, dateOnly(today)).Scan(
		&item.ID, &item.UserID, &item.UserStatus, &item.Language, &item.Type,
		&item.Title, &description, &item.Amount, &item.WalletID, &categoryID,
		&item.Frequency, &item.Interval, &item.NextDate, &endDate,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Scheduled{}, pgx.ErrNoRows
		}
		return Scheduled{}, fmt.Errorf("lock recurring transaction %s: %w", id, err)
	}
	if description.Valid {
		item.Description = &description.String
	}
	if categoryID.Valid && categoryID.String != "" {
		item.CategoryID = &categoryID.String
	}
	if endDate.Valid {
		value := endDate.Time
		item.EndDate = &value
	}
	return item, nil
}

func (repository *postgresRepository) RecordFailure(ctx context.Context, id, reason string, failedAt time.Time) (*FailureNotification, error) {
	var notification *FailureNotification
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		var userID string
		notification = &FailureNotification{}
		err := tx.QueryRow(ctx, recordFailureSQL, id, truncate(reason, 150), failedAt).Scan(
			&userID, &notification.Title, &notification.Amount, &notification.Attempts,
			&notification.Deactivated, &notification.Reason,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			notification = nil
			return nil
		}
		if err != nil {
			return fmt.Errorf("update recurring transaction failure: %w", err)
		}
		if err := tx.QueryRow(ctx, failureRecipientSQL, userID).Scan(
			&notification.To, &notification.UserName, &notification.Language,
		); err != nil {
			return fmt.Errorf("load recurring failure recipient: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("record recurring transaction %s failure: %w", id, err)
	}
	return notification, nil
}

func truncate(value string, limit int) string {
	characters := []rune(value)
	if len(characters) > limit {
		characters = characters[:limit]
	}
	return string(characters)
}
