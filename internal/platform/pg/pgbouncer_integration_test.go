//go:build integration

package pg

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPgBouncerTransactionPoolingWithSimpleProtocol(t *testing.T) {
	connectionString := os.Getenv("TEST_PGBOUNCER_URL")
	if connectionString == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("TEST_PGBOUNCER_URL is required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set TEST_PGBOUNCER_URL to run the local PgBouncer integration test")
	}

	config, err := pgxpool.ParseConfig(connectionString)
	if err != nil {
		t.Fatalf("parse TEST_PGBOUNCER_URL: %v", err)
	}
	if config.ConnConfig.Host != "pgbouncer" || config.ConnConfig.Database != "bflow_test" {
		t.Fatal("integration test requires the local Docker PgBouncer service and bflow_test database")
	}
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	config.MaxConns = 1

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create PgBouncer test pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping through PgBouncer: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS pgbouncer_protocol_probe (id bigint PRIMARY KEY, value text NOT NULL)`); err != nil {
		t.Fatalf("create local probe table: %v", err)
	}

	id := time.Now().UnixNano()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM pgbouncer_protocol_probe WHERE id = $1`, id)
	}()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction through PgBouncer: %v", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `INSERT INTO pgbouncer_protocol_probe (id, value) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET value = EXCLUDED.value`, id, "first"); err != nil {
		t.Fatalf("insert with parameters and ON CONFLICT: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pgbouncer_protocol_probe (id, value) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET value = EXCLUDED.value`, id, "updated"); err != nil {
		t.Fatalf("upsert with parameters through PgBouncer: %v", err)
	}

	var value string
	if err := tx.QueryRow(ctx, `SELECT value FROM pgbouncer_protocol_probe WHERE id = $1`, id).Scan(&value); err != nil {
		t.Fatalf("read within transaction through PgBouncer: %v", err)
	}
	if value != "updated" {
		t.Fatalf("upsert value = %q, want updated", value)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit transaction through PgBouncer: %v", err)
	}
}
