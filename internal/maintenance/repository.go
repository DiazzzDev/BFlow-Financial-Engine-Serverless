package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const purgeExpiredKeysSQL = `DELETE FROM idempotency_keys WHERE expires_at < $1`

type database interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Repository interface {
	PurgeExpiredKeys(context.Context, time.Time) (int64, error)
}

type postgresRepository struct {
	database database
}

func NewRepository(database database) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) PurgeExpiredKeys(ctx context.Context, cutoff time.Time) (int64, error) {
	command, err := repository.database.Exec(ctx, purgeExpiredKeysSQL, cutoff)
	if err != nil {
		return 0, fmt.Errorf("delete expired idempotency keys: %w", err)
	}
	return command.RowsAffected(), nil
}
