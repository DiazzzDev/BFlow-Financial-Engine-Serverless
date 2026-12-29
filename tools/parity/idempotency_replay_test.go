package main

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGoReplayMatchesMonolithStatusAndBody(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	monoPool := openWriteParityPool(t, ctx, config.monolithDB)
	goPool := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	token := accessToken(t, config, time.Now())
	key := fmt.Sprintf("parity-replay-%d", time.Now().UnixNano())
	correlationID := key
	body := []byte(fmt.Sprintf(`{"title":"Parity idempotency","amount":1.25,"walletId":"00000000-0000-4000-8000-000000000201","date":%q}`,
		time.Now().Add(-6*time.Hour).Format("2006-01-02")))
	const userID = "00000000-0000-4000-8000-000000000101"
	const endpoint = "/api/v1/incomes"
	oldBalance := readWalletBalance(t, ctx, monoPool)
	var incomeID string
	t.Cleanup(func() {
		cleanupIncomeReplay(t, ctx, monoPool, goPool, goAdmin, key, correlationID, incomeID, oldBalance)
	})
	headers := map[string]string{"Idempotency-Key": key, "X-Correlation-Id": correlationID}
	first, err := postMonolithWithHeaders(config.monolithURL, token, endpoint, body, headers)
	if err != nil {
		t.Fatal(err)
	}
	if first.status != http.StatusCreated {
		t.Fatalf("monolith create status = %d, body %s", first.status, first.body)
	}
	incomeID = responseID(t, first.body)
	replay, err := postMonolithWithHeaders(config.monolithURL, token, endpoint, body, headers)
	if err != nil {
		t.Fatal(err)
	}
	if replay.status != first.status || string(replay.body) != string(first.body) {
		t.Fatalf("monolith replay differs: first=%d %s replay=%d %s", first.status, first.body, replay.status, replay.body)
	}
	copyMonolithKey(t, ctx, monoPool, goPool, key, userID, endpoint, body, first)
	request := idempotency.Request{Key: key, UserID: userID, Endpoint: endpoint, Body: body}
	var calls atomic.Int32
	got, err := (idempotency.Middleware{Pool: goPool}).Execute(ctx, request, func(context.Context, idempotency.Transaction) (idempotency.Result, error) {
		calls.Add(1)
		return idempotency.Result{}, nil
	})
	if err != nil || calls.Load() != 0 || got.StatusCode != replay.status || string(got.Body) != string(replay.body) {
		t.Fatalf("Go replay = (%d, %s, %v), operation calls=%d; monolith=%d %s", got.StatusCode, got.Body, err, calls.Load(), replay.status, replay.body)
	}
	t.Log("write parity cases: declared=1 executed=1 passed=1")
}

func readWalletBalance(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var balance string
	if err := pool.QueryRow(ctx, "SELECT balance::text FROM wallets WHERE id = '00000000-0000-4000-8000-000000000201'").Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}

func responseID(t *testing.T, body []byte) string {
	t.Helper()
	var envelope struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data.ID == "" {
		t.Fatalf("monolith response has no income ID: %s", body)
	}
	return envelope.Data.ID
}

func copyMonolithKey(t *testing.T, ctx context.Context, monoPool, goPool *pgxpool.Pool, key, userID, endpoint string, rawBody []byte, response httpWriteResponse) {
	t.Helper()
	var requestHash, responseBody string
	var status int
	var expiresAt, createdAt time.Time
	err := monoPool.QueryRow(ctx, `SELECT request_hash, status_code, response_body, expires_at, created_at
		FROM idempotency_keys WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3`, key, userID, endpoint).
		Scan(&requestHash, &status, &responseBody, &expiresAt, &createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if requestHash != idempotency.RequestHash(rawBody) || status != response.status || responseBody != string(response.body) {
		t.Fatalf("monolith idempotency row differs from raw request/response: hash=%q status=%d body=%q", requestHash, status, responseBody)
	}
	_, err = goPool.Exec(ctx, `INSERT INTO idempotency_keys
		(id, idempotency_key, user_id, endpoint, response_body, request_hash, status_code, created_at, expires_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8)`, key, userID, endpoint, responseBody, requestHash, status, createdAt, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
}

func cleanupIncomeReplay(t *testing.T, ctx context.Context, monoPool, goPool, goAdmin *pgxpool.Pool, key, correlationID, incomeID, oldBalance string) {
	t.Helper()
	if incomeID != "" {
		if _, err := monoPool.Exec(ctx, "DELETE FROM incomes WHERE id = $1::uuid", incomeID); err != nil {
			t.Errorf("delete parity income: %v", err)
		}
	}
	if _, err := monoPool.Exec(ctx, "UPDATE wallets SET balance = $1::numeric WHERE id = '00000000-0000-4000-8000-000000000201'", oldBalance); err != nil {
		t.Errorf("restore parity wallet balance: %v", err)
	}
	for _, pool := range []*pgxpool.Pool{monoPool, goAdmin} {
		if _, err := pool.Exec(ctx, "DELETE FROM audit_records WHERE correlation_id = $1", correlationID); err != nil {
			t.Errorf("delete parity audit record: %v", err)
		}
	}
	for _, pool := range []*pgxpool.Pool{monoPool, goPool} {
		if _, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key = $1", key); err != nil {
			t.Errorf("delete parity idempotency key: %v", err)
		}
	}
}
