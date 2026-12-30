package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/budgets"
	"github.com/diazzzdev/bflow-serverless/internal/wallets"
	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:funlen,gocognit // Shared fixtures compare every rejection response and both database states.
func TestWriteParityBudgetWalletRejections(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono := openWriteParityPool(t, ctx, config.monolithDB)
	goDB := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	t.Cleanup(ensureWritePlan(t, ctx, mono))
	t.Cleanup(ensureWritePlan(t, ctx, goAdmin))
	ownerToken := accessToken(t, config, time.Now())
	memberToken := accessTokenFor(t, config, "parity-member", time.Now())
	budgetHandler := budgets.NewWriteHandler(budgets.NewWriteService(budgets.NewWriteRepository(goDB, goDB)), nil)
	walletHandler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goDB, goDB)), nil)
	cases := []struct {
		name, subject, method, route, path, domain string
		body                                       []byte
		params                                     map[string]string
		status                                     int
	}{
		{name: "budget amount required", subject: "parity-owner", method: http.MethodPost,
			route: "POST /api/v1/budgets", path: "/api/v1/budgets", domain: "budget", status: http.StatusBadRequest,
			body: []byte(`{"period":"WEEKLY","startDate":"2020-01-01","thresholdWarning":70,"thresholdCritical":90,"scope":"CATEGORY_GLOBAL","categoryId":"00000000-0000-4000-8000-000000000301","currency":"USD"}`)},
		{name: "budget foreign wallet denied", subject: "parity-owner", method: http.MethodPost,
			route: "POST /api/v1/budgets", path: "/api/v1/budgets", domain: "budget", status: http.StatusForbidden,
			body: []byte(`{"amount":120,"period":"WEEKLY","startDate":"2020-01-01","thresholdWarning":70,"thresholdCritical":90,"scope":"WALLET","walletId":"00000000-0000-4000-8000-000000000202","currency":"USD"}`)},
		{name: "wallet negative initial value rejected", subject: "parity-owner", method: http.MethodPost,
			route: "POST /api/v1/wallets", path: "/api/v1/wallets", domain: "wallet", status: http.StatusBadRequest,
			body: []byte(`{"name":"Invalid parity wallet","description":"Rejected input","currency":"USD","initialValue":-1}`)},
		{name: "wallet opening balance cannot be negative", subject: "parity-owner", method: http.MethodPut,
			route: "PUT /api/v1/wallets/{id}/opening-balance", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/opening-balance", domain: "wallet", status: http.StatusBadRequest,
			params: map[string]string{"id": "00000000-0000-4000-8000-000000000201"},
			body:   []byte(`{"amount":-1}`)},
		{name: "wallet member cannot patch", subject: "parity-member", method: http.MethodPatch,
			route: "PATCH /api/v1/wallets/{id}", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201", domain: "wallet", status: http.StatusForbidden,
			params: map[string]string{"id": "00000000-0000-4000-8000-000000000201"},
			body:   []byte(`{"name":"Member edit","description":"Denied member edit"}`)},
		{name: "wallet member cannot remove a member", subject: "parity-member", method: http.MethodDelete,
			route: "DELETE /api/v1/wallets/{walletId}/members/{memberId}", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/members/00000000-0000-4000-8000-000000000102", domain: "wallet", status: http.StatusForbidden,
			params: map[string]string{"walletId": "00000000-0000-4000-8000-000000000201", "memberId": "00000000-0000-4000-8000-000000000102"}},
		{name: "wallet owner cannot remove owner", subject: "parity-owner", method: http.MethodDelete,
			route: "DELETE /api/v1/wallets/{walletId}/members/{memberId}", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/members/00000000-0000-4000-8000-000000000101", domain: "wallet", status: http.StatusConflict,
			params: map[string]string{"walletId": "00000000-0000-4000-8000-000000000201", "memberId": "00000000-0000-4000-8000-000000000101"}},
		{name: "wallet owner cannot remove missing member", subject: "parity-owner", method: http.MethodDelete,
			route: "DELETE /api/v1/wallets/{walletId}/members/{memberId}", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/members/00000000-0000-4000-8000-000000000299", domain: "wallet", status: http.StatusNotFound,
			params: map[string]string{"walletId": "00000000-0000-4000-8000-000000000201", "memberId": "00000000-0000-4000-8000-000000000299"}},
		{name: "wallet owner cannot leave", subject: "parity-owner", method: http.MethodDelete,
			route: "DELETE /api/v1/wallets/{walletId}/members/me", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/members/me", domain: "wallet", status: http.StatusConflict,
			params: map[string]string{"walletId": "00000000-0000-4000-8000-000000000201"}},
	}
	passed := 0
	for _, test := range cases {
		if t.Run(test.name, func(t *testing.T) {
			userID := "00000000-0000-4000-8000-000000000101"
			if test.subject == "parity-member" {
				userID = "00000000-0000-4000-8000-000000000102"
			}
			resource := "BUDGETS"
			if test.domain == "wallet" {
				resource = "WALLETS"
			}
			monoBefore := writeAuditCount(t, ctx, mono, userID, test.method, test.path, resource)
			goBefore := writeAuditCount(t, ctx, goAdmin, userID, test.method, test.path, resource)
			token := ownerToken
			if test.subject == "parity-member" {
				token = memberToken
			}
			monoResult, err := requestMonolith(config.monolithURL, token, test.method, test.path, test.body)
			if err != nil {
				t.Fatal(err)
			}
			goEvent := writeEvent(token, test.subject, test.method, test.route, test.path, test.params, test.body)
			var goResult events.APIGatewayV2HTTPResponse
			if test.domain == "budget" {
				goResult, err = budgetHandler.Handle(ctx, goEvent)
			} else {
				goResult, err = walletHandler.Handle(ctx, goEvent)
			}
			if err != nil {
				t.Fatal(err)
			}
			assertGeneratedWriteParity(t, monoResult.status, monoResult.body, goResult.StatusCode, []byte(goResult.Body))
			if monoResult.status != test.status {
				t.Fatalf("monolith status=%d want %d body=%s", monoResult.status, test.status, monoResult.body)
			}
			assertWriteAuditParity(t, ctx, mono, goAdmin, userID, test.method, test.path, resource, test.status, monoBefore, goBefore)
		}) {
			passed++
		}
	}
	t.Logf("write parity cases: declared=%d executed=%d passed=%d", len(cases), len(cases), passed)
}

type writeAuditRow struct {
	actorType string
	source    string
	method    string
	path      string
	resource  string
	status    int
	result    string
}

func assertWriteAuditParity(t *testing.T, ctx context.Context, mono, goDB *pgxpool.Pool, userID, method, path, resource string, status, monoBefore, goBefore int) {
	t.Helper()
	monoAfter := writeAuditCount(t, ctx, mono, userID, method, path, resource)
	goAfter := writeAuditCount(t, ctx, goDB, userID, method, path, resource)
	if monoAfter-monoBefore != 1 || goAfter-goBefore != 1 {
		t.Fatalf("audit rows added mono=%d Go=%d; want one each", monoAfter-monoBefore, goAfter-goBefore)
	}
	monoRow := latestWriteAudit(t, ctx, mono, userID, method, path, resource)
	goRow := latestWriteAudit(t, ctx, goDB, userID, method, path, resource)
	wantResult := "SUCCESS"
	if status >= 400 {
		wantResult = "FAILURE"
	}
	want := writeAuditRow{actorType: "USER", source: "WEB", method: method, path: path, resource: resource, status: status, result: wantResult}
	if monoRow != want || goRow != monoRow {
		t.Fatalf("audit differs: want=%+v monolith=%+v Go=%+v", want, monoRow, goRow)
	}
}

func writeAuditCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, method, path, resource string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE user_id=$1::uuid AND http_method=$2 AND path=$3 AND resource_type=$4`, userID, method, path, resource).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func latestWriteAudit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, method, path, resource string) writeAuditRow {
	t.Helper()
	var row writeAuditRow
	if err := pool.QueryRow(ctx, `SELECT actor_type,source,http_method,path,resource_type,http_status,result FROM audit_records WHERE user_id=$1::uuid AND http_method=$2 AND path=$3 AND resource_type=$4 ORDER BY created_at DESC LIMIT 1`, userID, method, path, resource).Scan(&row.actorType, &row.source, &row.method, &row.path, &row.resource, &row.status, &row.result); err != nil {
		t.Fatal(err)
	}
	return row
}
