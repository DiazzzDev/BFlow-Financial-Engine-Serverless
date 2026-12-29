package joblock

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTryAcquireUsesDatabaseTimeAndShedLockColumns(t *testing.T) {
	database := &recordingDatabase{rowsAffected: 1}
	store := New(database)

	acquired, err := store.TryAcquire(context.Background(), "recurringTransactions", "lambda:req-1", DefaultLockAtMostFor)
	if err != nil || !acquired {
		t.Fatalf("TryAcquire() = %v, %v; want true, nil", acquired, err)
	}
	for _, part := range []string{"INSERT INTO shedlock (name, lock_until, locked_at, locked_by)", "timezone('utc', CURRENT_TIMESTAMP)", "ON CONFLICT (name) DO UPDATE", "shedlock.lock_until <= timezone('utc', CURRENT_TIMESTAMP)"} {
		if !strings.Contains(database.query, part) {
			t.Errorf("acquire query missing %q: %s", part, database.query)
		}
	}
	if got, want := database.args[0], "recurringTransactions"; got != want {
		t.Fatalf("lock name argument = %v, want %q", got, want)
	}
	if got, want := database.args[2], "lambda:req-1"; got != want {
		t.Fatalf("lock owner argument = %v, want %q", got, want)
	}
}

func TestTryAcquireReturnsFalseWhenRowIsCurrentlyLocked(t *testing.T) {
	database := &recordingDatabase{rowsAffected: 0}
	acquired, err := New(database).TryAcquire(context.Background(), "idempotencyCleanup", "lambda:req-2", DefaultLockAtMostFor)
	if err != nil || acquired {
		t.Fatalf("TryAcquire() = %v, %v; want false, nil", acquired, err)
	}
}

func TestReleaseOnlyExpiresTheOwnedLock(t *testing.T) {
	database := &recordingDatabase{}
	if err := New(database).Release(context.Background(), "recurringTransactions", "lambda:req-1"); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"SET lock_until = timezone('utc', CURRENT_TIMESTAMP)", "WHERE name = $1 AND locked_by = $2"} {
		if !strings.Contains(database.query, part) {
			t.Errorf("release query missing %q: %s", part, database.query)
		}
	}
}

func TestWithLockRunsOnlyForAcquiredOwnerAndReleases(t *testing.T) {
	database := &recordingDatabase{rowsAffected: 1}
	var ran bool
	acquired, err := New(database).WithLock(context.Background(), "idempotencyCleanup", "lambda:req-3", DefaultLockAtMostFor,
		func(context.Context) error { ran = true; return nil })
	if err != nil || !acquired || !ran {
		t.Fatalf("WithLock() = %v, %v, ran=%v; want true, nil, true", acquired, err, ran)
	}
	if !strings.Contains(database.query, "WHERE name = $1 AND locked_by = $2") {
		t.Fatalf("last query was not release: %s", database.query)
	}
}

func TestWithLockDoesNotRunWhenUnavailable(t *testing.T) {
	database := &recordingDatabase{}
	var ran bool
	acquired, err := New(database).WithLock(context.Background(), "idempotencyCleanup", "lambda:req-4", DefaultLockAtMostFor,
		func(context.Context) error { ran = true; return nil })
	if err != nil || acquired || ran {
		t.Fatalf("WithLock() = %v, %v, ran=%v; want false, nil, false", acquired, err, ran)
	}
}

func TestWithLockReturnsCallbackErrorAndStillReleases(t *testing.T) {
	wantErr := errors.New("job failed")
	database := &recordingDatabase{rowsAffected: 1}
	_, err := New(database).WithLock(context.Background(), "idempotencyCleanup", "lambda:req-5", DefaultLockAtMostFor,
		func(context.Context) error { return wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("WithLock() error = %v, want %v", err, wantErr)
	}
	if !strings.Contains(database.query, "WHERE name = $1 AND locked_by = $2") {
		t.Fatalf("last query was not release: %s", database.query)
	}
}

type recordingDatabase struct {
	query        string
	args         []any
	rowsAffected int64
}

func (database *recordingDatabase) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	database.query = query
	database.args = append([]any(nil), args...)
	if strings.Contains(query, "INSERT INTO shedlock") && database.rowsAffected == 0 {
		return pgconn.NewCommandTag("INSERT 0 0"), nil
	}
	if strings.Contains(query, "INSERT INTO shedlock") {
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}
