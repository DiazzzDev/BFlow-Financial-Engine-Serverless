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
