package transactions

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

//nolint:gocognit,gocyclo // Ordered update checks preserve transaction, ownership, and idempotency behavior.
func (repository *postgresWriteRepository) Update(ctx context.Context, userID, id string, input WriteInput, kind string) (WriteResponse, error) {
	var item WriteResponse
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		stored, err := repository.load(ctx, tx, id, kind)
		if err != nil {
			return err
		}
		if err := checkMembership(ctx, tx, stored.WalletID, userID); err != nil {
			return err
		}
		if err := checkMembership(ctx, tx, input.WalletID, userID); err != nil {
			return err
		}
		if err := lockPair(ctx, tx, stored.WalletID, input.WalletID); err != nil {
			return err
		}
		if err := validateCategory(ctx, tx, input.CategoryID, kind, input.Language); err != nil {
			return err
		}
		if err := updateFinancialBalances(ctx, tx, stored, input, kind); err != nil {
			return err
		}
		recurringID, err := syncRecurring(ctx, tx, stored, userID, input.WalletID, input.CategoryID, input, kind)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, updateTransactionSQL(tableFor(kind)), id, strings.TrimSpace(input.Title), input.Description,
			input.Amount, input.Date, input.WalletID, input.CategoryID, input.Recurring, input.RecurrencePattern, recurringID); err != nil {
			return fmt.Errorf("update %s: %w", kind, err)
		}
		if kind == "expense" {
			if err := evaluateExpenseBudgets(ctx, tx, input.WalletID, input.CategoryID); err != nil {
				return err
			}
			if stored.WalletID != input.WalletID {
				if err := evaluateExpenseBudgets(ctx, tx, stored.WalletID, textPointer(stored.CategoryID)); err != nil {
					return err
				}
			}
		}
		item, err = loadWriteResponse(ctx, tx, id, kind)
		return err
	})
	return item, err
}

func updateFinancialBalances(ctx context.Context, tx pgx.Tx, stored storedTransaction, input WriteInput, kind string) error {
	if stored.WalletID == input.WalletID {
		delta := decimalDifference(input.Amount, stored.Amount)
		if kind == "expense" {
			delta = decimalDifference(stored.Amount, input.Amount)
		}
		if delta == "0.00" {
			return nil
		}
		return adjustWallet(ctx, tx, input.WalletID, delta)
	}
	oldDelta, newDelta := "-"+stored.Amount, input.Amount
	if kind == "expense" {
		oldDelta, newDelta = stored.Amount, "-"+input.Amount
	}
	if err := adjustWallet(ctx, tx, stored.WalletID, oldDelta); err != nil {
		return err
	}
	return adjustWallet(ctx, tx, input.WalletID, newDelta)
}

func decimalDifference(left, right string) string {
	first, _ := new(big.Rat).SetString(left)
	second, _ := new(big.Rat).SetString(right)
	return first.Sub(first, second).FloatString(2)
}
