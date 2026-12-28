//go:build integration

package maintenance

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPurgeExpiredKeysWithLimitedRole(t *testing.T) {
	appURL, adminURL := os.Getenv("PARITY_WRITE_DATABASE_URL"), os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if appURL == "" || adminURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("PARITY_WRITE_DATABASE_URL and PARITY_WRITE_ADMIN_DATABASE_URL are required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set isolated app and admin database URLs")
	}
	ctx := context.Background()
	appPool := openPool(t, ctx, appURL)
	adminPool := openPool(t, ctx, adminURL)
	prefix := fmt.Sprintf("maintenance-%d", time.Now().UnixNano())
	keys := []string{prefix + "-expired", prefix + "-valid"}
	t.Cleanup(func() {
		for _, key := range keys {
			if _, err := adminPool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key=$1", key); err != nil {
				t.Errorf("clean maintenance fixture: %v", err)
			}
		}
	})
	_, err := adminPool.Exec(ctx, `INSERT INTO idempotency_keys
		(id,idempotency_key,user_id,endpoint,response_body,request_hash,status_code,created_at,expires_at)
		VALUES (gen_random_uuid(),$1,'00000000-0000-4000-8000-000000000101'::uuid,'/maintenance',
		'{}','hash',201,now()-interval '2 days',now()-interval '1 day'),
		(gen_random_uuid(),$2,'00000000-0000-4000-8000-000000000101'::uuid,'/maintenance',
		'{}','hash',201,now(),now()+interval '1 day')`, keys[0], keys[1])
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := NewRepository(appPool).PurgeExpiredKeys(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("deleted=%d, want 1", deleted)
	}
	var expired, valid int
	if err := adminPool.QueryRow(ctx, "SELECT count(*) FROM idempotency_keys WHERE idempotency_key=$1", keys[0]).Scan(&expired); err != nil {
		t.Fatal(err)
	}
	if err := adminPool.QueryRow(ctx, "SELECT count(*) FROM idempotency_keys WHERE idempotency_key=$1", keys[1]).Scan(&valid); err != nil {
		t.Fatal(err)
	}
	if expired != 0 || valid != 1 {
		t.Fatalf("expired/valid rows remaining = %d/%d, want 0/1", expired, valid)
	}
}

func openPool(t *testing.T, ctx context.Context, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
