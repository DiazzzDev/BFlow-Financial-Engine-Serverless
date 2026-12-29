package main

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transfers"
	"github.com/jackc/pgx/v5/pgxpool"
)

const transferWritePath = "/api/v1/tranfers"

func TestTransferIdempotencyReplayAndConflict(t *testing.T) {
	ctx, db, handler, token, key, body := setupIdempotentTransfer(t)
	first, err := handler.Handle(ctx, transferKeyEvent(token, key, body))
	if err != nil {
		t.Fatal(err)
	}
	if first.StatusCode != http.StatusCreated || first.Headers["location"] == "" {
		t.Fatalf("first keyed transfer = (%d, %v), want 201 with Location", first.StatusCode, first.Headers)
	}
	replay, err := handler.Handle(ctx, transferKeyEvent(token, key, body))
	if err != nil {
		t.Fatal(err)
	}
	if replay.StatusCode != first.StatusCode || replay.Body != first.Body {
		t.Fatalf("replay differs: first=(%d,%s) replay=(%d,%s)", first.StatusCode, first.Body, replay.StatusCode, replay.Body)
	}
	if replay.Headers["location"] != "" {
		t.Fatalf("replay unexpectedly returned Location header %q", replay.Headers["location"])
	}
	assertTransferAppliedOnce(t, ctx, db, body)
	assertTransferKeyContract(t, ctx, db, key, body, first.StatusCode, first.Body)
	changedBody := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":26.00,"description":"Q13 keyed parity"}`, writeParityWallet, writeParitySecondWallet))
	conflict, err := handler.Handle(ctx, transferKeyEvent(token, key, changedBody))
	if err != nil {
		t.Fatal(err)
	}
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("changed payload status=%d, want 409: %s", conflict.StatusCode, conflict.Body)
	}
	assertTransferAppliedOnce(t, ctx, db, body)
	t.Log("idempotency cases: replay identical status/body and conflicting payload 409")
}

func TestConcurrentTransferRequestsWithSameKeyWriteOnce(t *testing.T) {
	defer goroutineleak.Track(t)()
	ctx, db, handler, token, key, body := setupIdempotentTransfer(t)
	var group sync.WaitGroup
	responses := make(chan transferHTTPResult, 2)
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			response, err := handler.Handle(ctx, transferKeyEvent(token, key, body))
			responses <- transferHTTPResult{response: response, err: err}
		}()
	}
	group.Wait()
	close(responses)
	var first string
	for result := range responses {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.response.StatusCode != http.StatusCreated {
			t.Fatalf("concurrent transfer status=%d body=%s", result.response.StatusCode, result.response.Body)
		}
		if first == "" {
			first = result.response.Body
		} else if result.response.Body != first {
			t.Fatalf("concurrent results differ: %s / %s", first, result.response.Body)
		}
	}
	assertTransferAppliedOnce(t, ctx, db, body)
	var keyRows int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM idempotency_keys WHERE idempotency_key=$1 AND user_id=$2::uuid AND endpoint=$3", key, writeParityUser, transferWritePath).Scan(&keyRows); err != nil {
		t.Fatal(err)
	}
	if keyRows != 1 {
		t.Fatalf("same-key concurrent calls persisted %d idempotency rows, want 1", keyRows)
	}
	t.Log("idempotency concurrency: two identical requests returned the same 201/body and wrote one transfer")
}

type transferHTTPResult struct {
	response events.APIGatewayV2HTTPResponse
	err      error
}

func setupIdempotentTransfer(t *testing.T) (context.Context, *pgxpool.Pool, *transfers.WriteHandler, string, string, []byte) {
	t.Helper()
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated Go write parity environment")
	}
	ctx := context.Background()
	db := openWriteParityPool(t, ctx, config.goDB)
	admin := openWriteParityAdminPool(t, ctx, config)
	if _, err := admin.Exec(ctx, "DELETE FROM transfer WHERE description=$1 AND user_id=$2::uuid", "Q13 keyed parity", writeParityUser); err != nil {
		t.Fatal(err)
	}
	fromBalance, fromVersion := walletStateByID(t, ctx, db, writeParityWallet)
	toBalance, toVersion := walletStateByID(t, ctx, db, writeParitySecondWallet)
	ensureTransferMembership(t, ctx, db)
	resetTransferWallet(t, ctx, db, writeParityWallet, "1425.00")
	resetTransferWallet(t, ctx, db, writeParitySecondWallet, "200.00")
	key := fmt.Sprintf("q13-transfer-%d", time.Now().UnixNano())
	description := "Q13 keyed parity"
	body := []byte(fmt.Sprintf(`{"fromWalletId":%q,"toWalletId":%q,"amount":25.00,"description":%q}`, writeParityWallet, writeParitySecondWallet, description))
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM transfer WHERE description=$1 AND user_id=$2::uuid", description, writeParityUser); err != nil {
			t.Errorf("cleanup keyed transfer: %v", err)
		}
		if _, err := db.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key=$1 AND user_id=$2::uuid AND endpoint=$3", key, writeParityUser, transferWritePath); err != nil {
			t.Errorf("cleanup transfer idempotency key: %v", err)
		}
		restoreTransferWallet(t, ctx, db, writeParityWallet, fromBalance, fromVersion)
		restoreTransferWallet(t, ctx, db, writeParitySecondWallet, toBalance, toVersion)
		if _, err := db.Exec(ctx, "DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid", writeParitySecondWallet, writeParityUser); err != nil {
			t.Errorf("cleanup transfer membership: %v", err)
		}
	})
	handler := transfers.NewWriteHandler(transfers.NewService(transfers.NewRepository(db, db)), idempotency.Middleware{Pool: db}, nil)
	return ctx, db, handler, accessToken(t, config, time.Now()), key, body
}

func transferKeyEvent(token, key string, body []byte) events.APIGatewayV2HTTPRequest {
	event := transferEvent(token, transferWritePath, body)
	event.Headers["Idempotency-Key"] = key
	return event
}

func assertTransferAppliedOnce(t *testing.T, ctx context.Context, db *pgxpool.Pool, body []byte) {
	t.Helper()
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM transfer WHERE description='Q13 keyed parity' AND user_id=$1::uuid", writeParityUser).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 || balanceForWallet(t, ctx, db, writeParityWallet) != "1400.00" || balanceForWallet(t, ctx, db, writeParitySecondWallet) != "225.00" {
		t.Fatalf("keyed transfer applied more than once or balance mismatch: rows=%d from=%s to=%s request=%s", count, balanceForWallet(t, ctx, db, writeParityWallet), balanceForWallet(t, ctx, db, writeParitySecondWallet), body)
	}
}

func assertTransferKeyContract(t *testing.T, ctx context.Context, db *pgxpool.Pool, key string, requestBody []byte, status int, responseBody string) {
	t.Helper()
	var gotUser, endpoint, hash, savedBody string
	var gotStatus int
	var ttlSeconds float64
	err := db.QueryRow(ctx, `SELECT user_id::text,endpoint,request_hash,response_body,status_code,
		extract(epoch FROM (expires_at-created_at)) FROM idempotency_keys
		WHERE idempotency_key=$1`, key).Scan(&gotUser, &endpoint, &hash, &savedBody, &gotStatus, &ttlSeconds)
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != writeParityUser || endpoint != transferWritePath || hash != idempotency.RequestHash(requestBody) || savedBody != responseBody || gotStatus != status || ttlSeconds != 86400 {
		t.Fatalf("persisted transfer key differs from shared contract: user=%s endpoint=%s hash=%s status=%d ttl=%f body=%s", gotUser, endpoint, hash, gotStatus, ttlSeconds, savedBody)
	}
}
