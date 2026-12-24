package wallets

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

const lockOpeningBalanceSQL = `SELECT initial_value::text FROM wallets WHERE id=$1::uuid FOR UPDATE`
const updateOpeningBalanceSQL = `UPDATE wallets SET initial_value=$2::numeric, balance=balance+($2::numeric-initial_value), updated_at=now(), version=version+1 WHERE id=$1::uuid`
const clearDefaultWalletSQL = `UPDATE wallet_users SET is_default=false WHERE user_id=$1::uuid AND is_default=true`
const setDefaultWalletSQL = `UPDATE wallet_users SET is_default=true WHERE wallet_id=$1::uuid AND user_id=$2::uuid AND role='OWNER'`

func (repository *postgresWriteRepository) SetOpeningBalance(ctx context.Context, userID, walletID string, amount money.Decimal) (wallet Wallet, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		if err := requireWalletOwner(ctx, tx, walletID, userID); err != nil {
			return err
		}
		var current string
		err := tx.QueryRow(ctx, lockOpeningBalanceSQL, walletID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrWalletNotAccessible
		}
		if err != nil {
			return fmt.Errorf("lock wallet opening balance: %w", err)
		}
		if _, err := tx.Exec(ctx, updateOpeningBalanceSQL, walletID, amount); err != nil {
			return fmt.Errorf("update wallet opening balance: %w", err)
		}
		wallet, err = readWrittenWallet(ctx, tx, userID, walletID)
		return err
	})
	return wallet, err
}

func (repository *postgresWriteRepository) SetDefault(ctx context.Context, userID, walletID string) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		if err := requireWalletOwner(ctx, tx, walletID, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, clearDefaultWalletSQL, userID); err != nil {
			return fmt.Errorf("clear current default wallet: %w", err)
		}
		result, err := tx.Exec(ctx, setDefaultWalletSQL, walletID, userID)
		if err != nil {
			return fmt.Errorf("set default wallet: %w", err)
		}
		if result.RowsAffected() == 0 {
			return ErrWalletNotAccessible
		}
		return nil
	})
}

func requireWalletOwner(ctx context.Context, tx pgx.Tx, walletID, userID string) error {
	role, err := walletRole(ctx, tx, walletID, userID)
	if err != nil {
		return err
	}
	if role != "OWNER" {
		return ErrWalletOwnerOnly
	}
	return nil
}
