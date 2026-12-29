//go:build integration

package polar

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPolarDuplicateEventIsAppliedOncePostgres(t *testing.T) {
	defer goroutineleak.Track(t)()
	connectionString := os.Getenv("TEST_DATABASE_URL")
	if connectionString == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("TEST_DATABASE_URL is required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set TEST_DATABASE_URL to run the Postgres integration test")
	}
	config, err := pgx.ParseConfig(connectionString)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	if config.Database != "bflow_test" ||
		(config.Host != "localhost" && config.Host != "127.0.0.1" && config.Host != "::1" && config.Host != "postgres") {
		t.Fatal("integration tests require a local Docker Postgres service and database bflow_test")
	}

	ctx := context.Background()
	admin, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect to integration Postgres: %v", err)
	}
	defer admin.Close(ctx)

	schema := fmt.Sprintf("polar_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
	}()

	poolConfig, err := pgxpool.ParseConfig(connectionString)
	if err != nil {
		t.Fatalf("parse pool connection: %v", err)
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	defer pool.Close()
	createPolarTestSchema(t, ctx, pool)

	userID := "00000000-0000-4000-8000-000000000001"
	subscriptionID := "00000000-0000-4000-8000-000000000002"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email) VALUES ($1, 'user@example.com')`, userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO plans (id, code) VALUES ('00000000-0000-4000-8000-000000000003', 'PRO')`); err != nil {
		t.Fatalf("insert plan: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO subscriptions (id, user_id, plan_id, status, provider, auto_renew)
		VALUES ($1, $2, '00000000-0000-4000-8000-000000000003', 'PENDING_ACTIVATION', 'polar', TRUE)`,
		subscriptionID, userID); err != nil {
		t.Fatalf("insert subscription: %v", err)
	}

	body := fmt.Sprintf(`{"type":"subscription.active","data":{"id":"polar-sub-1","status":"active","metadata":{"userId":%q}}}`, userID)
	handler := NewHandler(NewService(NewRepository(pool), nil), "local-test-secret", nil)
	timestamp := fmtTimestamp(time.Now())
	signature := sign(body, "evt_duplicate", timestamp, "local-test-secret")
	request := functionURLRequest(body, "evt_duplicate", timestamp, signature)
	type webhookResult struct {
		status int
		err    error
	}
	results := make(chan webhookResult, 2)
	start := make(chan struct{})
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			response, err := handler.Handle(ctx, request)
			results <- webhookResult{status: response.StatusCode, err: err}
		}()
	}
	close(start)
	group.Wait()
	close(results)
	for result := range results {
		if result.err != nil || result.status != 200 {
			t.Fatalf("concurrent webhook status=%d error=%v, want 200", result.status, result.err)
		}
	}

	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM processed_payment_events WHERE event_id = 'evt_duplicate'`).Scan(&eventCount); err != nil {
		t.Fatalf("count processed events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("processed event rows = %d, want 1", eventCount)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM subscriptions WHERE id = $1`, subscriptionID).Scan(&status); err != nil {
		t.Fatalf("read updated subscription: %v", err)
	}
	if status != "ACTIVE" {
		t.Fatalf("subscription status = %s, want ACTIVE", status)
	}
}

func createPolarTestSchema(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	statements := []string{
		`CREATE TABLE users (id uuid PRIMARY KEY, email text NOT NULL UNIQUE)`,
		`CREATE TABLE plans (id uuid PRIMARY KEY, code varchar(50) NOT NULL UNIQUE)`,
		`CREATE TABLE subscriptions (
			id uuid PRIMARY KEY, user_id uuid NOT NULL, plan_id uuid NOT NULL,
			status varchar(32) NOT NULL, provider varchar(20) NOT NULL,
			provider_subscription_id varchar(255), provider_customer_id varchar(255),
			provider_product_id varchar(255), trial_ends_at timestamptz,
			current_period_end timestamptz, next_billing_at timestamptz,
			provider_event_at timestamptz, ends_at timestamptz, canceled_at timestamptz,
			auto_renew boolean NOT NULL, cancel_at_period_end boolean NOT NULL DEFAULT false,
			checkout_reference varchar(100), created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now())`,
		`CREATE TABLE processed_payment_events (
			event_id varchar(128) PRIMARY KEY, type varchar(64) NOT NULL,
			received_at timestamptz NOT NULL DEFAULT now())`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create integration schema table: %v", err)
		}
	}
}
