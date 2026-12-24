package idempotency

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresAtomicExecution(t *testing.T) {
	dsn := os.Getenv("PARITY_WRITE_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PARITY_WRITE_DATABASE_URL to the isolated local parity database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	t.Run("key save failure rolls back domain write", func(t *testing.T) {
		assertSaveFailureRollsBack(t, ctx, pool)
	})
	t.Run("concurrent request replays exactly once", func(t *testing.T) {
		assertConcurrentReplay(t, ctx, pool)
	})
}

func assertSaveFailureRollsBack(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	caseName := integrationCaseName("rollback")
	request := integrationRequest(caseName)
	request.Key = strings.Repeat("k", 256)
	cleanupIntegrationCase(t, ctx, pool, request, caseName)
	result, err := (Middleware{Pool: pool}).Execute(ctx, request, insertDomainWrite(caseName))
	if err == nil || result.StatusCode != 0 {
		t.Fatalf("Execute() = (%+v, %v), want key persistence error", result, err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM parity_idempotency_writes WHERE case_name = $1", caseName).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("domain writes after key error = %d, want rollback", count)
	}
}

func assertConcurrentReplay(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	caseName := integrationCaseName("concurrent")
	request := integrationRequest(caseName)
	request.Key = " opaque/" + caseName + " "
	request.Body = []byte(" {\"amount\":1.00} \n")
	cleanupIntegrationCase(t, ctx, pool, request, caseName)
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	operation := func(ctx context.Context, tx pgx.Tx) (Result, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		_, err := tx.Exec(ctx, `INSERT INTO parity_idempotency_writes(case_name, calls)
			VALUES ($1, 1) ON CONFLICT (case_name) DO UPDATE SET calls = parity_idempotency_writes.calls + 1`, caseName)
		return Result{StatusCode: 201, Body: []byte(`{"created":true}`)}, err
	}
	results := make(chan executionResult, 2)
	go runExecution(ctx, pool, request, operation, results)
	<-started
	go runExecution(ctx, pool, request, operation, results)
	select {
	case early := <-results:
		close(release)
		t.Fatalf("second execution completed before first commit: %+v", early)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("concurrent errors = %v / %v", first.err, second.err)
	}
	if calls.Load() != 1 || first.result.StatusCode != second.result.StatusCode || !bytes.Equal(first.result.Body, second.result.Body) {
		t.Fatalf("calls/results = %d / %+v / %+v", calls.Load(), first.result, second.result)
	}
	var writes int
	if err := pool.QueryRow(ctx, "SELECT calls FROM parity_idempotency_writes WHERE case_name = $1", caseName).Scan(&writes); err != nil {
		t.Fatal(err)
	}
	if writes != 1 {
		t.Fatalf("committed domain calls = %d, want 1", writes)
	}
	assertPersistedContract(t, ctx, pool, request, first.result)
}

func assertPersistedContract(t *testing.T, ctx context.Context, pool *pgxpool.Pool, request Request, want Result) {
	t.Helper()
	var key, userID, endpoint, hash, body string
	var status int
	var ttl time.Duration
	err := pool.QueryRow(ctx, `SELECT idempotency_key, user_id::text, endpoint, request_hash,
		status_code, response_body, expires_at - created_at
		FROM idempotency_keys WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3`,
		request.Key, request.UserID, request.Endpoint).
		Scan(&key, &userID, &endpoint, &hash, &status, &body, &ttl)
	if err != nil {
		t.Fatal(err)
	}
	if key != request.Key || userID != request.UserID || endpoint != request.Endpoint || hash != RequestHash(request.Body) {
		t.Fatalf("stored idempotency identity/hash = %q/%q/%q/%q", key, userID, endpoint, hash)
	}
	if status != want.StatusCode || body != string(want.Body) || ttl < 24*time.Hour-time.Second || ttl > 24*time.Hour {
		t.Fatalf("stored status/body/TTL = %d/%q/%s, want %d/%q/24h", status, body, ttl, want.StatusCode, want.Body)
	}
}

func cleanupIntegrationCase(t *testing.T, ctx context.Context, pool *pgxpool.Pool, request Request, caseName string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3", request.Key, request.UserID, request.Endpoint); err != nil {
			t.Errorf("delete idempotency test row: %v", err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM parity_idempotency_writes WHERE case_name = $1", caseName); err != nil {
			t.Errorf("delete idempotency test write: %v", err)
		}
	})
}

type executionResult struct {
	result Result
	err    error
}

func runExecution(ctx context.Context, pool *pgxpool.Pool, request Request, operation Operation, results chan<- executionResult) {
	result, err := (Middleware{Pool: pool}).Execute(ctx, request, operation)
	results <- executionResult{result: result, err: err}
}

func integrationRequest(caseName string) Request {
	return Request{Key: "key-" + caseName, UserID: "00000000-0000-4000-8000-000000000101", Endpoint: "/api/v1/expenses", Body: []byte(`{"amount":1.00}`)}
}

func insertDomainWrite(caseName string) Operation {
	return func(ctx context.Context, tx pgx.Tx) (Result, error) {
		_, err := tx.Exec(ctx, "INSERT INTO parity_idempotency_writes(case_name, calls) VALUES ($1, 1)", caseName)
		return Result{StatusCode: 201, Body: []byte(`{"created":true}`)}, err
	}
}

func integrationCaseName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}
