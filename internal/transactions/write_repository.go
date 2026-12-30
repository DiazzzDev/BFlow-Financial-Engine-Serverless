package transactions

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type writeDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresWriteRepository struct {
	database writeDatabase
	beginner pg.Beginner
}

// NewWriteRepository constructs a new WriteRepository.
func NewWriteRepository(database writeDatabase, beginner pg.Beginner) WriteRepository {
	return &postgresWriteRepository{database: database, beginner: beginner}
}

func (repository *postgresWriteRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, resolveWriteUserSQL, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve active transaction writer: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresWriteRepository) RecordAudit(ctx context.Context, userID, method, path, resource string, status int) error {
	result := "SUCCESS"
	if status >= 400 {
		result = "FAILURE"
	}
	_, err := repository.database.Exec(ctx, transactionAuditSQL, userID, method, path, resource, status, result)
	if err != nil {
		return fmt.Errorf("insert %s transaction audit: %w", resource, err)
	}
	return nil
}

func (repository *postgresWriteRepository) load(ctx context.Context, queryer pg.QueryRower, id, kind string) (storedTransaction, error) {
	var row storedTransaction
	err := queryer.QueryRow(ctx, loadTransactionSQL(tableFor(kind)), id).Scan(
		&row.ID, &row.WalletID, &row.Amount, &row.CategoryID, &row.Recurring, &row.Pattern, &row.RecurringID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedTransaction{}, ErrWriteNotFound
	}
	if err != nil {
		return storedTransaction{}, fmt.Errorf("load %s transaction: %w", kind, err)
	}
	return row, nil
}

func tableFor(kind string) string {
	if kind == "income" {
		return "incomes"
	}
	return "expenses"
}
