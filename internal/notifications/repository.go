package notifications

import (
	"context"
	"database/sql"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5/pgtype"
)

const listNotificationsSQL = `
	SELECT id::text, title, message, type, "read", created_at,
	       reference_id::text
	FROM notifications
	WHERE user_id = $1::uuid
	ORDER BY created_at DESC
`

const unreadNotificationCountSQL = `
	SELECT count(*)
	FROM notifications
	WHERE user_id = $1::uuid
	  AND "read" = false
`

type postgresRepository struct {
	database pg.Queryer
}

func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) ListNotifications(ctx context.Context, userID string) ([]Notification, error) {
	rows, err := repository.database.Query(ctx, listNotificationsSQL, userID)
	if err != nil {
		return nil, &repositoryError{operation: "query user notifications", cause: err}
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		var item Notification
		var read sql.NullBool
		var referenceID pgtype.Text
		if err := rows.Scan(&item.ID, &item.Title, &item.Message, &item.Type, &read, &item.CreatedAt, &referenceID); err != nil {
			return nil, &repositoryError{operation: "scan notification", cause: err}
		}
		if read.Valid {
			item.Read = &read.Bool
		}
		if referenceID.Valid {
			item.ReferenceID = &referenceID.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate notifications", cause: err}
	}
	return items, nil
}

func (repository *postgresRepository) UnreadCount(ctx context.Context, userID string) (int64, error) {
	var count int64
	if err := repository.database.QueryRow(ctx, unreadNotificationCountSQL, userID).Scan(&count); err != nil {
		return 0, &repositoryError{operation: "count unread notifications", cause: err}
	}
	return count, nil
}
