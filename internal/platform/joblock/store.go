package joblock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/jackc/pgx/v5/pgconn"
)

// DefaultLockAtMostFor matches the monolith ShedLock maximum lock duration.
const DefaultLockAtMostFor = time.Hour

const acquireSQL = `
INSERT INTO shedlock (name, lock_until, locked_at, locked_by)
VALUES (
	$1,
	timezone('utc', CURRENT_TIMESTAMP) + make_interval(secs => $2),
	timezone('utc', CURRENT_TIMESTAMP),
	$3
)
ON CONFLICT (name) DO UPDATE
SET lock_until = timezone('utc', CURRENT_TIMESTAMP) + make_interval(secs => $2),
	locked_at = timezone('utc', CURRENT_TIMESTAMP),
	locked_by = $3
WHERE shedlock.name = $1
	AND shedlock.lock_until <= timezone('utc', CURRENT_TIMESTAMP)`

const releaseSQL = `
UPDATE shedlock
SET lock_until = timezone('utc', CURRENT_TIMESTAMP)
WHERE name = $1 AND locked_by = $2`

type database interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Store implements the PostgreSQL lock contract used by ShedLock's
// JdbcTemplateLockProvider with usingDbTime() and lockAtLeastFor=PT0S.
type Store struct {
	database database
}

// New creates a ShedLock-compatible store backed by the shared database table.
func New(database database) *Store {
	return &Store{database: database}
}

// InvocationOwner gives each Lambda request a distinct locked_by value.
func InvocationOwner(ctx context.Context, jobName string) string {
	functionName := os.Getenv("AWS_LAMBDA_FUNCTION_NAME")
	if functionName == "" {
		functionName = "local"
	}
	requestID := ""
	if lambdaContext, ok := lambdacontext.FromContext(ctx); ok {
		requestID = lambdaContext.AwsRequestID
	}
	if requestID == "" {
		requestID = fmt.Sprintf("local-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%s:%s:%s", functionName, jobName, requestID)
}

// TryAcquire atomically creates or takes an expired lock row. owner must be
// unique to the current invocation so a stale invocation cannot release a
// later owner's lock.
func (store *Store) TryAcquire(ctx context.Context, name, owner string, lockAtMostFor time.Duration) (bool, error) {
	if name == "" || owner == "" {
		return false, errors.New("job lock name and owner are required")
	}
	if lockAtMostFor <= 0 {
		return false, errors.New("job lock maximum duration must be positive")
	}
	command, err := store.database.Exec(ctx, acquireSQL, name, lockAtMostFor.Seconds(), owner)
	if err != nil {
		return false, fmt.Errorf("acquire job lock %q: %w", name, err)
	}
	return command.RowsAffected() > 0, nil
}

// Release updates only lock_until and only when the current invocation still
// owns the row. ShedLock leaves the row, locked_at and locked_by in place.
func (store *Store) Release(ctx context.Context, name, owner string) error {
	if name == "" || owner == "" {
		return errors.New("job lock name and owner are required")
	}
	if _, err := store.database.Exec(ctx, releaseSQL, name, owner); err != nil {
		return fmt.Errorf("release job lock %q: %w", name, err)
	}
	return nil
}

// WithLock runs run only when the named lock is acquired. acquired is false
// when another scheduler currently owns the lock.
func (store *Store) WithLock(ctx context.Context, name, owner string, lockAtMostFor time.Duration, run func(context.Context) error) (acquired bool, err error) {
	acquired, err = store.TryAcquire(ctx, name, owner, lockAtMostFor)
	if err != nil || !acquired {
		return acquired, err
	}
	defer func() {
		// Lambda can cancel its invocation context at the deadline. Preserve a
		// bounded cleanup context so the lock can still be released then.
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if releaseErr := store.Release(releaseCtx, name, owner); releaseErr != nil && err == nil {
			err = releaseErr
		}
	}()
	if run == nil {
		return true, errors.New("job lock callback is required")
	}
	return true, run(ctx)
}
