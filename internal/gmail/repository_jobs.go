package gmail

import (
	"context"
	"fmt"
	"time"
)

func (repository *postgresRepository) FindConnectedAccounts(ctx context.Context) ([]ConnectedAccount, error) {
	rows, err := repository.database.Query(ctx, `
		SELECT user_id::text,wallet_id::text,id::text FROM gmail_integrations
		WHERE status='CONNECTED' AND wallet_id IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query connected gmail integrations: %w", err)
	}
	defer rows.Close()
	accounts := make([]ConnectedAccount, 0)
	for rows.Next() {
		var account ConnectedAccount
		if err := rows.Scan(&account.UserID, &account.WalletID, &account.IntegrationID); err != nil {
			return nil, fmt.Errorf("scan connected gmail integration: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connected gmail integrations: %w", err)
	}
	return accounts, nil
}

func (repository *postgresRepository) DeleteExpiredOAuthStates(ctx context.Context, now time.Time) (int64, error) {
	tag, err := repository.database.Exec(ctx, `DELETE FROM gmail_oauth_states WHERE expires_at<$1`, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired gmail OAuth states: %w", err)
	}
	return tag.RowsAffected(), nil
}
