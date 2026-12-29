//go:build integration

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

	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresAtomicExecution(t *testing.T) {
	dsn := os.Getenv("PARITY_WRITE_DATABASE_URL")
	adminDSN := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if dsn == "" || adminDSN == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("PARITY_WRITE_DATABASE_URL and PARITY_WRITE_ADMIN_DATABASE_URL are required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set isolated application and admin database URLs")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer adminPool.Close()
	t.Run("key save failure rolls back domain write", func(t *testing.T) {
		assertSaveFailureRollsBack(t, ctx, pool, adminPool)
	})
	t.Run("concurrent request replays exactly once", func(t *testing.T) {
		assertConcurrentReplay(t, ctx, pool, adminPool)
	})
}

func assertSaveFailureRollsBack(t *testing.T, ctx context.Context, pool, admin *pgxpool.Pool) {
	t.Helper()
	caseName := integrationCaseName("rollback")
	request := integrationRequest(caseName)
	request.Key = strings.Repeat("k", 256)
	cleanupIntegrationCase(t, ctx, pool, admin, request, caseName)
	result, err := (Middleware{Pool: pool}).Execute(ctx, request, insertDomainWrite(caseName))
	if err == nil || result.StatusCode != 0 {
		t.Fatalf("Execute() = (%+v, %v), want key persistence error", result, err)
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE correlation_id = $1", caseName).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("domain writes after key error = %d, want rollback", count)
	}
}

func assertConcurrentReplay(t *testing.T, ctx context.Context, pool, admin *pgxpool.Pool) {
	t.Helper()
	defer goroutineleak.Track(t)()
	caseName := integrationCaseName("concurrent")
	request := integrationRequest(caseName)
	request.Key = " opaque/" + caseName + " "
	request.Body = []byte(" {\"amount\":1.00} \n")
	cleanupIntegrationCase(t, ctx, pool, admin, request, caseName)
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	operation := func(ctx context.Context, tx Transaction) (Result, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		_, err := tx.Exec(ctx, `INSERT INTO audit_records
			(id,user_id,actor_type,source,http_method,path,resource_type,http_status,result,correlation_id)
			VALUES (gen_random_uuid(),$1::uuid,'USER','WEB','POST',$2,'EXPENSES',201,'SUCCESS',$3)`,
			request.UserID, request.Endpoint, caseName)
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
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE correlation_id = $1", caseName).Scan(&writes); err != nil {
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

func cleanupIntegrationCase(t *testing.T, ctx context.Context, pool, admin *pgxpool.Pool, request Request, caseName string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3", request.Key, request.UserID, request.Endpoint); err != nil {
			t.Errorf("delete idempotency test row: %v", err)
		}
		if _, err := admin.Exec(ctx, "DELETE FROM audit_records WHERE correlation_id = $1", caseName); err != nil {
			t.Errorf("delete idempotency domain test row: %v", err)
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
	return func(ctx context.Context, tx Transaction) (Result, error) {
		_, err := tx.Exec(ctx, `INSERT INTO audit_records
			(id,user_id,actor_type,source,http_method,path,resource_type,http_status,result,correlation_id)
			VALUES (gen_random_uuid(),'00000000-0000-4000-8000-000000000101'::uuid,'USER','WEB','POST',
			'/api/v1/expenses','EXPENSES',201,'SUCCESS',$1)`, caseName)
		return Result{StatusCode: 201, Body: []byte(`{"created":true}`)}, err
	}
}

func integrationCaseName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}
