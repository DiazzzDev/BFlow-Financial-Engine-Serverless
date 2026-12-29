package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transfers"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTransferFailureRollsBackBothBalances(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated admin database URL is required for rollback characterization")
	}
	ctx := context.Background()
	mono := openWriteParityPool(t, ctx, config.monolithDB)
	goDB := openWriteParityPool(t, ctx, config.goDB)
	monoAdmin := openWriteParityPool(t, ctx, config.monolithDB)
	goAdmin := openWriteParityPool(t, ctx, config.writeAdminDB)
	ensureTransferMembership(t, ctx, mono)
	ensureTransferMembership(t, ctx, goDB)
	installTransferFailureTrigger(t, ctx, monoAdmin)
	installTransferFailureTrigger(t, ctx, goAdmin)
	t.Cleanup(func() {
		removeTransferFailureTrigger(t, ctx, monoAdmin)
		removeTransferFailureTrigger(t, ctx, goAdmin)
	})
	monoFrom, monoFromVersion := walletStateByID(t, ctx, mono, writeParityWallet)
	monoTo, monoToVersion := walletStateByID(t, ctx, mono, writeParitySecondWallet)
	goFrom, goFromVersion := walletStateByID(t, ctx, goDB, writeParityWallet)
	goTo, goToVersion := walletStateByID(t, ctx, goDB, writeParitySecondWallet)
	resetTransferWallet(t, ctx, mono, writeParityWallet, "1425.00")
	resetTransferWallet(t, ctx, mono, writeParitySecondWallet, "200.00")
	resetTransferWallet(t, ctx, goDB, writeParityWallet, "1425.00")
	resetTransferWallet(t, ctx, goDB, writeParitySecondWallet, "200.00")
	t.Cleanup(func() {
		restoreTransferWallet(t, ctx, mono, writeParityWallet, monoFrom, monoFromVersion)
		restoreTransferWallet(t, ctx, mono, writeParitySecondWallet, monoTo, monoToVersion)
		restoreTransferWallet(t, ctx, goDB, writeParityWallet, goFrom, goFromVersion)
		restoreTransferWallet(t, ctx, goDB, writeParitySecondWallet, goTo, goToVersion)
		for _, pool := range []*pgxpool.Pool{mono, goDB} {
			if _, err := pool.Exec(ctx, "DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid", writeParitySecondWallet, writeParityUser); err != nil {
				t.Errorf("cleanup transfer membership: %v", err)
			}
		}
	})
	token := accessToken(t, config, time.Now())
	body := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":25.00}`, writeParityWallet, writeParitySecondWallet))
	monoResult, err := postMonolith(config.monolithURL, token, "/api/v1/tranfers", body)
	if err != nil {
		t.Fatal(err)
	}
	handler := transfers.NewWriteHandler(transfers.NewService(transfers.NewRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, nil)
	goResult, err := handler.Handle(ctx, transferEvent(token, "/api/v1/tranfers", body))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoResult.status, monoResult.body, goResult.StatusCode, []byte(goResult.Body))
	if monoResult.status != http.StatusInternalServerError {
		t.Fatalf("forced insert failure status=%d, want 500", monoResult.status)
	}
	for label, pool := range map[string]*pgxpool.Pool{"monolith": mono, "Go": goDB} {
		if from, to := balanceForWallet(t, ctx, pool, writeParityWallet), balanceForWallet(t, ctx, pool, writeParitySecondWallet); from != "1425.00" || to != "200.00" {
			t.Fatalf("%s transfer failure did not roll back balances: from=%s to=%s", label, from, to)
		}
	}
	t.Log("write parity cases: declared=1 executed=1 passed=1; transfer insert failure rolled back both wallet updates")
}

func installTransferFailureTrigger(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	removeTransferFailureTrigger(t, ctx, pool)
	_, err := pool.Exec(ctx, `CREATE FUNCTION parity_fail_transfer() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'parity forced transfer insert failure'; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER parity_fail_transfer BEFORE INSERT ON transfer FOR EACH ROW EXECUTE FUNCTION parity_fail_transfer()`); err != nil {
		t.Fatal(err)
	}
}

func removeTransferFailureTrigger(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "DROP TRIGGER IF EXISTS parity_fail_transfer ON transfer"); err != nil {
		t.Errorf("drop transfer parity failure trigger: %v", err)
	}
	if _, err := pool.Exec(ctx, "DROP FUNCTION IF EXISTS parity_fail_transfer()"); err != nil {
		t.Errorf("drop transfer parity failure function: %v", err)
	}
}
