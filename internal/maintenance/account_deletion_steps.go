package maintenance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func personalReceiptKeys(ctx context.Context, tx pgx.Tx, userID string, wallets []string) ([]string, error) {
	rows, err := tx.Query(ctx, accountDeletionReceiptKeysSQL, userID, wallets)
	if err != nil {
		return nil, fmt.Errorf("load personal receipt object keys: %w", err)
	}
	defer rows.Close()
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("scan receipt object key: %w", err)
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func reassignAccountHistory(ctx context.Context, tx pgx.Tx, userID string) error {
	steps := []struct{ query, name string }{
		{reassignAccountExpensesSQL, "expense history"}, {reassignAccountIncomesSQL, "income history"},
		{reassignAccountTransfersSQL, "transfer history"}, {reassignAccountReceiptUploadsSQL, "receipt uploads"},
		{reassignAccountStoredFilesSQL, "receipt file ownership"},
	}
	for _, step := range steps {
		if _, err := tx.Exec(ctx, step.query, userID, accountDeletionGhostID); err != nil {
			return fmt.Errorf("reassign account %s: %w", step.name, err)
		}
	}
	return nil
}

func deleteAccountMemberships(ctx context.Context, tx pgx.Tx, userID string, personalWallets []string) error {
	if err := execAccountDelete(ctx, tx, `DELETE FROM wallet_users WHERE user_id=$1::uuid`, userID); err != nil {
		return err
	}
	if len(personalWallets) == 0 {
		return nil
	}
	return execAccountDelete(ctx, tx, `DELETE FROM wallets WHERE id=ANY($1::uuid[])`, personalWallets)
}

func snapshotAccountBilling(ctx context.Context, tx pgx.Tx, userID, email string) error {
	if err := execAccountDelete(ctx, tx, reassignAccountSubscriptionsSQL, userID, accountDeletionGhostID, email); err != nil {
		return err
	}
	return execAccountDelete(ctx, tx, reassignAccountPaymentsSQL, userID, accountDeletionGhostID, email)
}

func deleteAccountRow(ctx context.Context, tx pgx.Tx, userID string) error {
	return execAccountDelete(ctx, tx, `DELETE FROM users WHERE id=$1::uuid`, userID)
}

func execAccountDelete(ctx context.Context, tx pgx.Tx, query string, args ...any) error {
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("execute account deletion statement: %w", err)
	}
	return nil
}
