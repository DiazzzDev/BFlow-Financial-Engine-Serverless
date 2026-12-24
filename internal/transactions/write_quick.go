package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/jackc/pgx/v5"
)

func (repository *postgresWriteRepository) CreateQuick(ctx context.Context, tx idempotency.Transaction, userID string, input QuickWriteInput, kind string) (WriteResponse, error) {
	walletID, err := defaultOwnedWallet(ctx, tx, userID)
	if err != nil {
		return WriteResponse{}, err
	}
	if err := lockWallet(ctx, tx, walletID, ErrWalletNotFound); err != nil {
		return WriteResponse{}, err
	}
	delta := input.Amount
	query := insertQuickIncomeSQL
	if kind == "expense" {
		delta = "-" + delta
		query = insertQuickExpenseSQL
	}
	if err := adjustWallet(ctx, tx, walletID, delta); err != nil {
		return WriteResponse{}, err
	}
	date := businessToday().Format("2006-01-02")
	var id string
	if err := tx.QueryRow(ctx, query, input.Amount, date, walletID, userID).Scan(&id); err != nil {
		return WriteResponse{}, fmt.Errorf("insert quick %s: %w", kind, err)
	}
	if kind == "expense" {
		if err := evaluateExpenseBudgets(ctx, tx, walletID, nil); err != nil {
			return WriteResponse{}, err
		}
	}
	item, err := loadWriteResponse(ctx, tx, id, kind)
	if err != nil {
		return WriteResponse{}, err
	}
	item.Quick = true
	return item, nil
}

func defaultOwnedWallet(ctx context.Context, queryer idempotency.Transaction, userID string) (string, error) {
	var walletID string
	if err := queryer.QueryRow(ctx, defaultOwnedWalletSQL, userID).Scan(&walletID); err != nil {
		if err == pgx.ErrNoRows {
			return "", ErrNoOwnedWallet
		}
		return "", fmt.Errorf("load default owned wallet: %w", err)
	}
	return walletID, nil
}
