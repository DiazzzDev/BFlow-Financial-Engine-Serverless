package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// WithTx runs an operation in a transaction and commits or rolls it back.
func WithTx(ctx context.Context, beginner Beginner, operation func(pgx.Tx) error) error {
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if operation == nil {
		return rollbackWithError(ctx, tx, fmt.Errorf("transaction operation is required"))
	}
	if err := operation(tx); err != nil {
		return rollbackWithError(ctx, tx, fmt.Errorf("execute transaction: %w", err))
	}
	if err := tx.Commit(ctx); err != nil {
		return rollbackWithError(ctx, tx, fmt.Errorf("commit transaction: %w", err))
	}
	return nil
}

func rollbackWithError(ctx context.Context, tx pgx.Tx, operationErr error) error {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return errors.Join(operationErr, fmt.Errorf("rollback transaction: %w", err))
	}
	return operationErr
}
