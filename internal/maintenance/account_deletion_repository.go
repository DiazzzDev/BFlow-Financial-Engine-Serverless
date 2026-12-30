package maintenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

func (repository *postgresRepository) HardDeleteAccount(ctx context.Context, userID string, cutoff time.Time,
	deleteObject func(context.Context, string) error, deleteIdentity func(context.Context, string) error) (bool, error) {
	if repository.beginner == nil {
		return false, fmt.Errorf("hard-delete account requires PostgreSQL transaction support")
	}
	deleted := false
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		account, found, err := lockDueAccount(ctx, tx, userID, cutoff)
		if err != nil || !found {
			return err
		}
		if err := verifyGhostUser(ctx, tx); err != nil {
			return err
		}
		if err := deleteAccountPostgresState(ctx, tx, userID, account, deleteObject); err != nil {
			return err
		}
		if err := deleteIdentity(ctx, account.CognitoSubject); err != nil {
			return fmt.Errorf("delete Cognito identity: %w", err)
		}
		if err := deleteAccountRow(ctx, tx, userID); err != nil {
			return err
		}
		deleted = true
		return nil
	})
	return deleted, err
}

func deleteAccountPostgresState(ctx context.Context, tx pgx.Tx, userID string, account deletableAccount,
	deleteObject func(context.Context, string) error) error {
	personal, _, err := classifyAccountWallets(ctx, tx, userID)
	if err != nil {
		return err
	}
	if err := deleteAccountConfiguration(ctx, tx, userID); err != nil {
		return err
	}
	if err := deleteAccountPersonalWallets(ctx, tx, userID, personal, deleteObject); err != nil {
		return err
	}
	if err := reassignAccountHistory(ctx, tx, userID); err != nil {
		return err
	}
	if err := deleteAccountMemberships(ctx, tx, userID, personal); err != nil {
		return err
	}
	return snapshotAccountBilling(ctx, tx, userID, account.Email)
}

type deletableAccount struct{ Email, CognitoSubject string }

func lockDueAccount(ctx context.Context, tx pgx.Tx, userID string, cutoff time.Time) (deletableAccount, bool, error) {
	var account deletableAccount
	err := tx.QueryRow(ctx, accountDeletionUserSQL, userID, cutoff).Scan(&account.Email, &account.CognitoSubject)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, false, nil
	}
	if err != nil {
		return account, false, fmt.Errorf("lock pending account: %w", err)
	}
	return account, true, nil
}

func verifyGhostUser(ctx context.Context, tx pgx.Tx) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1::uuid)`, accountDeletionGhostID).Scan(&exists); err != nil {
		return fmt.Errorf("check system ghost account: %w", err)
	}
	if !exists {
		return fmt.Errorf("system ghost account is missing")
	}
	return nil
}

func classifyAccountWallets(ctx context.Context, tx pgx.Tx, userID string) ([]string, []string, error) {
	rows, err := tx.Query(ctx, accountDeletionWalletsSQL, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("query account wallets: %w", err)
	}
	defer rows.Close()
	personal, shared := []string{}, []string{}
	for rows.Next() {
		var walletID string
		var members int64
		if err := rows.Scan(&walletID, &members); err != nil {
			return nil, nil, fmt.Errorf("scan account wallet: %w", err)
		}
		if members > 1 {
			shared = append(shared, walletID)
		} else {
			personal = append(personal, walletID)
		}
	}
	return personal, shared, rows.Err()
}

func deleteAccountConfiguration(ctx context.Context, tx pgx.Tx, userID string) error {
	if err := execAccountDelete(ctx, tx, `DELETE FROM budgets WHERE user_id=$1::uuid`, userID); err != nil {
		return err
	}
	return execAccountDelete(ctx, tx, `DELETE FROM recurring_transactions WHERE user_id=$1::uuid`, userID)
}

func deleteAccountPersonalWallets(ctx context.Context, tx pgx.Tx, userID string, wallets []string, deleteObject func(context.Context, string) error) error {
	if len(wallets) == 0 {
		return nil
	}
	keys, err := personalReceiptKeys(ctx, tx, userID, wallets)
	if err != nil {
		return err
	}
	for _, query := range []string{deletePersonalTransfersSQL, deletePersonalExpensesSQL, deletePersonalIncomesSQL, deletePersonalReceiptUploadsSQL} {
		if err := execAccountDelete(ctx, tx, query, wallets); err != nil {
			return err
		}
	}
	if len(keys) == 0 {
		return nil
	}
	if err := execAccountDelete(ctx, tx, deletePersonalStoredFilesSQL, keys); err != nil {
		return err
	}
	for _, key := range keys {
		if deleteObject == nil {
			return fmt.Errorf("S3 receipt object deleter is required")
		}
		if err := deleteObject(ctx, key); err != nil {
			return fmt.Errorf("delete receipt object: %w", err)
		}
	}
	return nil
}
