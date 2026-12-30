package transactions

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/jackc/pgx/v5"
)

type postgresNotificationStore struct{ database writeDatabase }

// NewWriteNotificationStore constructs a new WriteNotificationStore.
func NewWriteNotificationStore(database writeDatabase) effects.NotificationStore {
	return &postgresNotificationStore{database: database}
}

func (store *postgresNotificationStore) Recipient(ctx context.Context, userID string) (effects.Recipient, error) {
	var recipient effects.Recipient
	err := store.database.QueryRow(ctx, notificationRecipientSQL, userID).Scan(&recipient.Email, &recipient.Name, &recipient.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return effects.Recipient{}, nil
	}
	if err != nil {
		return effects.Recipient{}, fmt.Errorf("load budget notification recipient: %w", err)
	}
	return recipient, nil
}

func (store *postgresNotificationStore) EnabledTokens(ctx context.Context, userID string) ([]effects.DeviceToken, error) {
	rows, err := store.database.Query(ctx, enabledNotificationTokensSQL, userID)
	if err != nil {
		return nil, fmt.Errorf("query enabled notification tokens: %w", err)
	}
	defer rows.Close()
	tokens := make([]effects.DeviceToken, 0)
	for rows.Next() {
		var token effects.DeviceToken
		if err := rows.Scan(&token.ID, &token.Token); err != nil {
			return nil, fmt.Errorf("scan notification token: %w", err)
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate notification tokens: %w", err)
	}
	return tokens, nil
}

func (store *postgresNotificationStore) DisableToken(ctx context.Context, id string) error {
	if _, err := store.database.Exec(ctx, disableNotificationTokenSQL, id); err != nil {
		return fmt.Errorf("disable notification token: %w", err)
	}
	return nil
}
