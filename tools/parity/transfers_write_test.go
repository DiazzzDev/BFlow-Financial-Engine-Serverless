package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transfers"
	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:funlen,gocognit,gocyclo // Keep transfer creation, replay, and cross-database balance checks in one parity case.
func TestTransferCreateParityOnMonolithRoute(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	if _, err := goAdmin.Exec(ctx, "DELETE FROM transfer WHERE description='Q13 transfer' AND user_id=$1::uuid", writeParityUser); err != nil {
		t.Fatal(err)
	}
	fromBalance, fromVersion := walletStateByID(t, ctx, mono, writeParityWallet)
	toBalance, toVersion := walletStateByID(t, ctx, mono, writeParitySecondWallet)
	goFromBalance, goFromVersion := walletStateByID(t, ctx, goDB, writeParityWallet)
	goToBalance, goToVersion := walletStateByID(t, ctx, goDB, writeParitySecondWallet)
	var monoID, goID string
	t.Cleanup(func() {
		cleanupTransferParity(t, ctx, mono, monoID, fromBalance, fromVersion, toBalance, toVersion)
		cleanupTransferParity(t, ctx, goAdmin, goID, goFromBalance, goFromVersion, goToBalance, goToVersion)
	})
	resetTransferWallet(t, ctx, mono, "00000000-0000-4000-8000-000000000201", "1425.00")
	resetTransferWallet(t, ctx, goDB, "00000000-0000-4000-8000-000000000201", "1425.00")
	resetTransferWallet(t, ctx, mono, writeParitySecondWallet, "200.00")
	resetTransferWallet(t, ctx, goDB, writeParitySecondWallet, "200.00")
	token := accessToken(t, config, time.Now())
	handler := transfers.NewWriteHandler(transfers.NewService(transfers.NewRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, nil)
	path := "/api/v1/tranfers"
	deniedBody := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":1.00}`, writeParityWallet, writeParitySecondWallet))
	monoDenied, err := postMonolith(config.monolithURL, token, path, deniedBody)
	if err != nil {
		t.Fatal(err)
	}
	goDenied, err := handler.Handle(ctx, transferEvent(token, path, deniedBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoDenied.status, monoDenied.body, goDenied.StatusCode, []byte(goDenied.Body))
	if monoDenied.status != http.StatusForbidden {
		t.Fatalf("unshared-wallet transfer status=%d, want 403", monoDenied.status)
	}
	invalidBody := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q}`, writeParityWallet, writeParitySecondWallet))
	monoInvalid, err := postMonolith(config.monolithURL, token, path, invalidBody)
	if err != nil {
		t.Fatal(err)
	}
	goInvalid, err := handler.Handle(ctx, transferEvent(token, path, invalidBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoInvalid.status, monoInvalid.body, goInvalid.StatusCode, []byte(goInvalid.Body))
	if monoInvalid.status != http.StatusBadRequest {
		t.Fatalf("missing-amount transfer status=%d, want 400", monoInvalid.status)
	}
	sameWalletBody := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":1.00}`, writeParityWallet, writeParityWallet))
	monoSameWallet, err := postMonolith(config.monolithURL, token, path, sameWalletBody)
	if err != nil {
		t.Fatal(err)
	}
	goSameWallet, err := handler.Handle(ctx, transferEvent(token, path, sameWalletBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoSameWallet.status, monoSameWallet.body, goSameWallet.StatusCode, []byte(goSameWallet.Body))
	if monoSameWallet.status != http.StatusConflict {
		t.Fatalf("same-wallet transfer status=%d, want 409", monoSameWallet.status)
	}
	ensureTransferMembership(t, ctx, mono)
	ensureTransferMembership(t, ctx, goDB)
	insufficientBody := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":2000.00}`, writeParityWallet, writeParitySecondWallet))
	monoInsufficient, err := postMonolith(config.monolithURL, token, path, insufficientBody)
	if err != nil {
		t.Fatal(err)
	}
	goInsufficient, err := handler.Handle(ctx, transferEvent(token, path, insufficientBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoInsufficient.status, monoInsufficient.body, goInsufficient.StatusCode, []byte(goInsufficient.Body))
	if monoInsufficient.status != http.StatusConflict {
		t.Fatalf("insufficient-balance transfer status=%d, want 409", monoInsufficient.status)
	}
	before := map[string]int{
		"monolith-audit": writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, path, "TRANSFERS"),
		"go-audit":       writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "TRANSFERS"),
	}
	monoKeysBefore, goKeysBefore := transferIdempotencyCount(t, ctx, mono, path), transferIdempotencyCount(t, ctx, goDB, path)
	body := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":25.00,"description":"Q13 transfer"}`, writeParityWallet, writeParitySecondWallet))
	monoCreated, err := postMonolith(config.monolithURL, token, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if monoCreated.status == http.StatusCreated {
		monoID = writeResponseID(t, monoCreated.body)
	}
	goCreated, err := handler.Handle(ctx, transferEvent(token, path, body))
	if err != nil {
		t.Fatal(err)
	}
	if goCreated.StatusCode == http.StatusCreated {
		goID = writeResponseID(t, []byte(goCreated.Body))
	}
	assertGeneratedWriteParity(t, monoCreated.status, monoCreated.body, goCreated.StatusCode, []byte(goCreated.Body))
	if monoCreated.status != http.StatusCreated {
		t.Fatalf("transfer status=%d, want 201", monoCreated.status)
	}
	monoLocation := strings.TrimSuffix(monoCreated.headers.Get("Location"), "/"+monoID)
	goLocation := strings.TrimSuffix(goCreated.Headers["location"], "/"+goID)
	if monoLocation != goLocation {
		t.Fatalf("Location differs: monolith=%q Go=%q", monoCreated.headers.Get("Location"), goCreated.Headers["location"])
	}
	assertTransferRowsEqual(t, ctx, mono, monoID, goDB, goID)
	if got := balanceForWallet(t, ctx, mono, writeParityWallet); got != "1400.00" || balanceForWallet(t, ctx, goDB, writeParityWallet) != got {
		t.Fatalf("origin balance monolith/Go=%s/%s, want 1400.00", got, balanceForWallet(t, ctx, goDB, writeParityWallet))
	}
	if got := balanceForWallet(t, ctx, mono, writeParitySecondWallet); got != "225.00" || balanceForWallet(t, ctx, goDB, writeParitySecondWallet) != got {
		t.Fatalf("target balance monolith/Go=%s/%s, want 225.00", got, balanceForWallet(t, ctx, goDB, writeParitySecondWallet))
	}
	if after := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, path, "TRANSFERS"); after != before["monolith-audit"] {
		t.Fatalf("monolith typo route unexpectedly added audit rows: %d", after-before["monolith-audit"])
	}
	if after := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "TRANSFERS"); after != before["go-audit"] {
		t.Fatalf("Go typo route unexpectedly added audit rows: %d", after-before["go-audit"])
	}
	if transferIdempotencyCount(t, ctx, mono, path) != monoKeysBefore || transferIdempotencyCount(t, ctx, goDB, path) != goKeysBefore {
		t.Fatal("the monolith's actual transfer route must not use the idempotency filter")
	}
	t.Log("write parity cases: declared=5 executed=5 passed=5; actual route /tranfers has no idempotency or audit filter")
}

func transferEvent(token, path string, body []byte) events.APIGatewayV2HTTPRequest {
	event := writeEvent(token, "parity-owner", http.MethodPost, "POST "+path, path, nil, body)
	event.RequestContext.DomainName = "monolith:8080"
	event.Headers["x-forwarded-proto"] = "http"
	return event
}

func transferIdempotencyCount(t *testing.T, ctx context.Context, db *pgxpool.Pool, path string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM idempotency_keys WHERE user_id=$1::uuid AND endpoint=$2", writeParityUser, path).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func cleanupTransferParity(t *testing.T, ctx context.Context, db *pgxpool.Pool, id, fromBalance string, fromVersion int, toBalance string, toVersion int) {
	t.Helper()
	if id != "" {
		if _, err := db.Exec(ctx, "DELETE FROM transfer WHERE id=$1::uuid", id); err != nil {
			t.Errorf("cleanup transfer row: %v", err)
		}
	}
	restoreTransferWallet(t, ctx, db, writeParityWallet, fromBalance, fromVersion)
	restoreTransferWallet(t, ctx, db, writeParitySecondWallet, toBalance, toVersion)
	if _, err := db.Exec(ctx, "DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid", writeParitySecondWallet, writeParityUser); err != nil {
		t.Errorf("cleanup temporary transfer membership: %v", err)
	}
}

func assertTransferRowsEqual(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoID string, goDB *pgxpool.Pool, goID string) {
	t.Helper()
	read := func(db *pgxpool.Pool, id string) [6]string {
		var row [6]string
		err := db.QueryRow(ctx, `SELECT from_wallet_id::text,to_wallet_id::text,amount::text,COALESCE(description,''),status,user_id::text
			FROM transfer WHERE id=$1::uuid`, id).Scan(&row[0], &row[1], &row[2], &row[3], &row[4], &row[5])
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	left, right := read(mono, monoID), read(goDB, goID)
	if left != right {
		t.Fatalf("transfer rows differ: monolith=%v Go=%v", left, right)
	}
}
