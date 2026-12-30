package maintenance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type countQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func countUserRows(ctx context.Context, database countQueryer, table, userID string) (int64, error) {
	var count int64
	query := "SELECT count(*) FROM " + table + " WHERE user_id=$1::uuid"
	if err := database.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count %s for account: %w", table, err)
	}
	return count, nil
}

func (repository *postgresRepository) planContributionRows(ctx context.Context, userID string, plan *AccountDeletionPlan) error {
	var err error
	plan.PersonalExpenses, err = countWalletUserRows(ctx, repository.database, "expenses", userID, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	plan.PersonalIncomes, err = countWalletUserRows(ctx, repository.database, "incomes", userID, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	plan.PersonalTransfers, err = countWalletTransfers(ctx, repository.database, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	plan.PersonalReceiptUploads, err = countWalletUserRows(ctx, repository.database, "receipt_uploads", userID, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	plan.SharedContributions, err = countSurvivingContributions(ctx, repository.database, userID, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	plan.ReceiptUploadsReassigned, err = countRowsNotInWallets(ctx, repository.database, "receipt_uploads", userID, plan.PersonalWalletIDs)
	if err != nil {
		return err
	}
	return repository.countReassignedReceiptFiles(ctx, userID, plan)
}

func countWalletUserRows(ctx context.Context, database countQueryer, table, userID string, walletIDs []string) (int64, error) {
	var count int64
	query := "SELECT count(*) FROM " + table + " WHERE user_id=$1::uuid AND wallet_id=ANY($2::uuid[])"
	if err := database.QueryRow(ctx, query, userID, walletIDs).Scan(&count); err != nil {
		return 0, fmt.Errorf("count personal %s: %w", table, err)
	}
	return count, nil
}

func countWalletTransfers(ctx context.Context, database countQueryer, walletIDs []string) (int64, error) {
	var count int64
	if err := database.QueryRow(ctx, `SELECT count(*) FROM transfer WHERE from_wallet_id=ANY($1::uuid[]) OR to_wallet_id=ANY($1::uuid[])`, walletIDs).Scan(&count); err != nil {
		return 0, fmt.Errorf("count personal transfers: %w", err)
	}
	return count, nil
}

func countSurvivingContributions(ctx context.Context, database countQueryer, userID string, personalWallets []string) (int64, error) {
	var expenses, incomes, transfers int64
	err := database.QueryRow(ctx, `SELECT count(*) FROM expenses WHERE user_id=$1::uuid AND NOT (wallet_id=ANY($2::uuid[]))`, userID, personalWallets).Scan(&expenses)
	if err != nil {
		return 0, fmt.Errorf("count shared expense contributions: %w", err)
	}
	err = database.QueryRow(ctx, `SELECT count(*) FROM incomes WHERE user_id=$1::uuid AND NOT (wallet_id=ANY($2::uuid[]))`, userID, personalWallets).Scan(&incomes)
	if err != nil {
		return 0, fmt.Errorf("count shared income contributions: %w", err)
	}
	err = database.QueryRow(ctx, `SELECT count(*) FROM transfer WHERE user_id=$1::uuid AND NOT (from_wallet_id=ANY($2::uuid[]) OR to_wallet_id=ANY($2::uuid[]))`, userID, personalWallets).Scan(&transfers)
	if err != nil {
		return 0, fmt.Errorf("count shared transfer contributions: %w", err)
	}
	return expenses + incomes + transfers, nil
}

func countRowsNotInWallets(ctx context.Context, database countQueryer, table, userID string, personalWallets []string) (int64, error) {
	var count int64
	query := "SELECT count(*) FROM " + table + " WHERE user_id=$1::uuid AND NOT (wallet_id=ANY($2::uuid[]))"
	if err := database.QueryRow(ctx, query, userID, personalWallets).Scan(&count); err != nil {
		return 0, fmt.Errorf("count surviving %s: %w", table, err)
	}
	return count, nil
}

func (repository *postgresRepository) countReassignedReceiptFiles(ctx context.Context, userID string, plan *AccountDeletionPlan) error {
	var count int64
	err := repository.database.QueryRow(ctx, `SELECT count(*) FROM stored_files sf WHERE sf.user_id=$1::uuid AND EXISTS (
	SELECT 1 FROM expenses e WHERE e.receipt_file_id=sf.id AND NOT (e.wallet_id=ANY($2::uuid[])))`, userID, plan.PersonalWalletIDs).Scan(&count)
	if err != nil {
		return fmt.Errorf("count surviving receipt file owners: %w", err)
	}
	plan.ReceiptFilesReassigned = count
	return nil
}
