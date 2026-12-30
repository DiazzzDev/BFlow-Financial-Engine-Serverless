package maintenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *postgresRepository) DueAccountDeletions(ctx context.Context, cutoff time.Time) ([]AccountDeletionCandidate, error) {
	rows, err := repository.database.Query(ctx, dueAccountDeletionsSQL, cutoff)
	if err != nil {
		return nil, fmt.Errorf("query due accounts: %w", err)
	}
	defer rows.Close()
	candidates := make([]AccountDeletionCandidate, 0)
	for rows.Next() {
		var candidate AccountDeletionCandidate
		if err := rows.Scan(&candidate.UserID); err != nil {
			return nil, fmt.Errorf("scan due account: %w", err)
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func (repository *postgresRepository) PlanAccountDeletion(ctx context.Context, userID string) (AccountDeletionPlan, error) {
	plan := AccountDeletionPlan{UserID: userID, SharedWalletIDs: []string{}, PersonalWalletIDs: []string{}, ReceiptObjectKeys: []string{}}
	var source string
	var cognitoSubject string
	err := repository.database.QueryRow(ctx, `SELECT picture_source::text,COALESCE(cognito_sub,'') FROM users WHERE id=$1::uuid`, userID).
		Scan(&source, &cognitoSubject)
	if errors.Is(err, pgx.ErrNoRows) {
		return plan, fmt.Errorf("account %s not found", userID)
	}
	if err != nil {
		return plan, fmt.Errorf("load account deletion plan user: %w", err)
	}
	plan.CognitoIdentityPresent = cognitoSubject != ""
	plan.ProfilePicturePreserved = source == "S3"
	if err := repository.planWallets(ctx, userID, &plan); err != nil {
		return plan, err
	}
	if err := repository.planAccountRows(ctx, userID, &plan); err != nil {
		return plan, err
	}
	if err := repository.planReceiptKeys(ctx, userID, &plan); err != nil {
		return plan, err
	}
	return plan, nil
}

func (repository *postgresRepository) planWallets(ctx context.Context, userID string, plan *AccountDeletionPlan) error {
	rows, err := repository.database.Query(ctx, accountDeletionWalletsSQL, userID)
	if err != nil {
		return fmt.Errorf("query account wallet memberships: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var walletID string
		var members int64
		if err := rows.Scan(&walletID, &members); err != nil {
			return fmt.Errorf("scan account wallet membership: %w", err)
		}
		if members > 1 {
			plan.SharedWalletIDs = append(plan.SharedWalletIDs, walletID)
		} else {
			plan.PersonalWalletIDs = append(plan.PersonalWalletIDs, walletID)
		}
	}
	return rows.Err()
}

func (repository *postgresRepository) planAccountRows(ctx context.Context, userID string, plan *AccountDeletionPlan) error {
	var err error
	plan.Budgets, err = countUserRows(ctx, repository.database, "budgets", userID)
	if err != nil {
		return err
	}
	plan.RecurringTransactions, err = countUserRows(ctx, repository.database, "recurring_transactions", userID)
	if err != nil {
		return err
	}
	plan.Memberships, err = countUserRows(ctx, repository.database, "wallet_users", userID)
	if err != nil {
		return err
	}
	plan.Subscriptions, err = countUserRows(ctx, repository.database, "subscriptions", userID)
	if err != nil {
		return err
	}
	plan.Payments, err = countUserRows(ctx, repository.database, "payments", userID)
	if err != nil {
		return err
	}
	plan.ReceiptUploadsReassigned, err = countUserRows(ctx, repository.database, "receipt_uploads", userID)
	if err != nil {
		return err
	}
	return repository.planContributionRows(ctx, userID, plan)
}

func (repository *postgresRepository) planReceiptKeys(ctx context.Context, userID string, plan *AccountDeletionPlan) error {
	rows, err := repository.database.Query(ctx, accountDeletionReceiptKeysSQL, userID, plan.PersonalWalletIDs)
	if err != nil {
		return fmt.Errorf("query account receipt object keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return fmt.Errorf("scan account receipt object key: %w", err)
		}
		plan.ReceiptObjectKeys = append(plan.ReceiptObjectKeys, key)
	}
	return rows.Err()
}
