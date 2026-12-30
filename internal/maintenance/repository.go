package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const purgeExpiredKeysSQL = `DELETE FROM idempotency_keys WHERE expires_at < $1`

type database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Repository exposes the database operations used by maintenance jobs.
type Repository interface {
	PurgeExpiredKeys(context.Context, time.Time) (int64, error)
	ExpireWalletInvitations(context.Context, time.Time) (int64, error)
	PurgeOrphanedFiles(context.Context, time.Time, time.Time, func(context.Context, storedFile) error) ([]string, error)
}

type postgresRepository struct {
	database database
	beginner pg.Beginner
}

// NewRepository builds the PostgreSQL maintenance repository.
func NewRepository(database database, beginners ...pg.Beginner) Repository {
	var beginner pg.Beginner
	if len(beginners) > 0 {
		beginner = beginners[0]
	} else if candidate, ok := database.(pg.Beginner); ok {
		beginner = candidate
	}
	return &postgresRepository{database: database, beginner: beginner}
}

func (repository *postgresRepository) PurgeExpiredKeys(ctx context.Context, cutoff time.Time) (int64, error) {
	command, err := repository.database.Exec(ctx, purgeExpiredKeysSQL, cutoff)
	if err != nil {
		return 0, fmt.Errorf("delete expired idempotency keys: %w", err)
	}
	return command.RowsAffected(), nil
}

func (repository *postgresRepository) ExpireWalletInvitations(ctx context.Context, cutoff time.Time) (expired int64, err error) {
	if repository.beginner == nil {
		return 0, fmt.Errorf("expire wallet invitations: PostgreSQL transaction support is required")
	}
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		command, execErr := tx.Exec(ctx, expireWalletInvitationsSQL, cutoff)
		if execErr != nil {
			return fmt.Errorf("update overdue wallet invitations: %w", execErr)
		}
		expired = command.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("expire overdue wallet invitations: %w", err)
	}
	return expired, nil
}
