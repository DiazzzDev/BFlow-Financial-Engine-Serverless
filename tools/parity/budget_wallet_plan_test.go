package main

import (
	"context"
	"errors"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ensureWritePlan(t *testing.T, ctx context.Context, pool *pgxpool.Pool) func() {
	t.Helper()
	var previous json.RawMessage
	err := pool.QueryRow(ctx, `SELECT to_jsonb(s) FROM subscriptions s
WHERE user_id='00000000-0000-4000-8000-000000000101' AND status='ACTIVE'`).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if len(previous) > 0 {
		if _, err := pool.Exec(ctx, `DELETE FROM subscriptions WHERE user_id='00000000-0000-4000-8000-000000000101' AND status='ACTIVE'`); err != nil {
			t.Fatal(err)
		}
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO subscriptions (id,user_id,plan_id,status,billing_amount,starts_at,ends_at,
		 auto_renew,created_at,updated_at,provider)
		SELECT '00000000-0000-4000-8000-000000000901'::uuid,
		 '00000000-0000-4000-8000-000000000101'::uuid,id,'ACTIVE',9.99,now(),now()+interval '1 year',
		 true,now(),now(),'test' FROM plans WHERE code='PRO_MONTHLY'
		ON CONFLICT (id) DO UPDATE SET status='ACTIVE'`)
	if err != nil {
		if len(previous) > 0 {
			_, _ = pool.Exec(ctx, `INSERT INTO subscriptions SELECT (jsonb_populate_record(NULL::subscriptions,$1::jsonb)).*`, string(previous))
		}
		t.Fatal(err)
	}
	return func() {
		removeWritePlan(t, ctx, pool)
		if len(previous) > 0 {
			if _, err := pool.Exec(ctx, `INSERT INTO subscriptions SELECT (jsonb_populate_record(NULL::subscriptions,$1::jsonb)).*`, string(previous)); err != nil {
				t.Errorf("restore previous active subscription fixture: %v", err)
			}
		}
	}
}

func removeWritePlan(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM subscriptions WHERE id='00000000-0000-4000-8000-000000000901'`); err != nil {
		t.Fatal(err)
	}
}

func assertWalletDefault(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoID string, goDB *pgxpool.Pool, goID string) {
	t.Helper()
	var monoDefault, goDefault bool
	query := `SELECT is_default FROM wallet_users WHERE wallet_id=$1::uuid AND user_id='00000000-0000-4000-8000-000000000101'`
	if err := mono.QueryRow(ctx, query, monoID).Scan(&monoDefault); err != nil {
		t.Fatal(err)
	}
	if err := goDB.QueryRow(ctx, query, goID).Scan(&goDefault); err != nil {
		t.Fatal(err)
	}
	if !monoDefault || monoDefault != goDefault {
		t.Fatalf("wallet default differs: monolith=%v Go=%v", monoDefault, goDefault)
	}
}
