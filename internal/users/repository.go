package users

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Begin(context.Context) (pgx.Tx, error)
}

// PostgresRepository is the public type used by this package.
type PostgresRepository struct{ db database }

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(db database) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// Sync performs the corresponding operation for this package.
func (repository *PostgresRepository) Sync(ctx context.Context, identity Identity) (string, bool, error) {
	var userID string
	var isNew bool
	err := pg.WithTx(ctx, repository.db, func(tx pgx.Tx) error {
		if err := lockSyncEmail(ctx, tx, identity.Email); err != nil {
			return err
		}
		id, created, err := syncUser(ctx, tx, identity)
		if err != nil {
			return err
		}
		if err := bootstrapUser(ctx, tx, id); err != nil {
			return err
		}
		userID, isNew = id, created
		return nil
	})
	return userID, isNew, err
}

func lockSyncEmail(ctx context.Context, tx pgx.Tx, email string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(lower($1), 0))", email)
	return err
}

func syncUser(ctx context.Context, tx pgx.Tx, identity Identity) (string, bool, error) {
	id, found, err := existingUserID(ctx, tx, identity.Subject, identity.Email)
	if err != nil {
		return "", false, err
	}
	if !found {
		id, err = createUser(ctx, tx, identity)
		return id, true, err
	}
	if err := updateCognitoUser(ctx, tx, id, identity); err != nil {
		return "", false, err
	}
	return id, false, nil
}

func existingUserID(ctx context.Context, tx pgx.Tx, subject, email string) (string, bool, error) {
	var id string
	err := tx.QueryRow(ctx, userBySubjectSQL, subject).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if err != pgx.ErrNoRows {
		return "", false, err
	}
	err = tx.QueryRow(ctx, userByEmailSQL, email).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if err == pgx.ErrNoRows {
		return "", false, nil
	}
	return "", false, err
}

const userBySubjectSQL = `SELECT id::text FROM users WHERE cognito_sub=$1 FOR UPDATE`
const userByEmailSQL = `SELECT id::text FROM users WHERE lower(email)=lower($1) FOR UPDATE`
