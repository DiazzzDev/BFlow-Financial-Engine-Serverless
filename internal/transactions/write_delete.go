package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

func (repository *postgresWriteRepository) Delete(ctx context.Context, userID, id, kind string) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		stored, err := repository.load(ctx, tx, id, kind)
		if err != nil {
			return err
		}
		if err := checkMembership(ctx, tx, stored.WalletID, userID); err != nil {
			return err
		}
		if err := lockWallet(ctx, tx, stored.WalletID, ErrWalletNotFound); err != nil {
			return err
		}
		delta := "-" + stored.Amount
		if kind == "expense" {
			delta = stored.Amount
		}
		if err := adjustWallet(ctx, tx, stored.WalletID, delta); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, deleteTransactionSQL(tableFor(kind)), id)
		if err != nil {
			return fmt.Errorf("delete %s: %w", kind, err)
		}
		if result.RowsAffected() == 0 {
			return ErrWriteNotFound
		}
		if kind == "expense" {
			return evaluateExpenseBudgets(ctx, tx, stored.WalletID, textPointer(stored.CategoryID))
		}
		return nil
	})
}
