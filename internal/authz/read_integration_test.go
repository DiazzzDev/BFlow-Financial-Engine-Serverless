//go:build integration

package authz

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWalletMembershipCannotReadForeignWallet(t *testing.T) {
	connectionString := os.Getenv("TEST_DATABASE_URL")
	if connectionString == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("TEST_DATABASE_URL is required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set TEST_DATABASE_URL to run the Postgres authorization integration test")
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

	schema := fmt.Sprintf("authz_read_test_%d", time.Now().UnixNano())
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

	for _, statement := range []string{
		`CREATE TABLE users (id uuid PRIMARY KEY, cognito_sub text UNIQUE, status text NOT NULL)`,
		`CREATE TABLE wallet_users (wallet_id uuid NOT NULL, user_id uuid NOT NULL)`,
		`CREATE TABLE budgets (id uuid NOT NULL, user_id uuid NOT NULL)`,
		`INSERT INTO users VALUES
			('00000000-0000-4000-8000-000000000001', 'owner-sub', 'ACTIVE'),
			('00000000-0000-4000-8000-000000000002', 'pending-sub', 'PENDING_DELETION')`,
		`INSERT INTO wallet_users VALUES
			('00000000-0000-4000-8000-000000000010', '00000000-0000-4000-8000-000000000001')`,
		`INSERT INTO budgets VALUES
			('00000000-0000-4000-8000-000000000020', '00000000-0000-4000-8000-000000000001')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create authorization fixtures: %v", err)
		}
	}

	userID, err := ResolveUserID(ctx, pool, "owner-sub", WalletDetail)
	if err != nil || userID != "00000000-0000-4000-8000-000000000001" {
		t.Fatalf("resolve active user: id=%q err=%v", userID, err)
	}
	if err := RequireWalletMember(ctx, pool, userID, "00000000-0000-4000-8000-000000000010"); err != nil {
		t.Fatalf("wallet member should be authorized: %v", err)
	}
	if err := RequireWalletMember(ctx, pool, userID, "00000000-0000-4000-8000-000000000011"); err != ErrWalletMembership {
		t.Fatalf("foreign/missing wallet membership error = %v, want ErrWalletMembership", err)
	}
	if err := RequireBudgetOwner(ctx, pool, userID, "00000000-0000-4000-8000-000000000021"); err != ErrBudgetNotOwned {
		t.Fatalf("foreign/missing budget error = %v, want ErrBudgetNotOwned", err)
	}
	if _, err := ResolveUserID(ctx, pool, "pending-sub", WalletDetail); err != ErrAccountNotActive {
		t.Fatalf("pending-deletion account error = %v, want ErrAccountNotActive", err)
	}
	if _, err := ResolveUserID(ctx, pool, "pending-sub", NotificationsList); err != nil {
		t.Fatalf("notification read must preserve monolith's no-active-check behavior, got %v", err)
	}
}
