package main

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/budgets"
	"github.com/diazzzdev/bflow-serverless/internal/wallets"
	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:funlen // The complete create/read/update/delete parity flow shares fixture state and assertions.
func TestWriteParityBudgetCRUD(t *testing.T) {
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
	resetWriteBudget(t, ctx, mono)
	resetWriteBudget(t, ctx, goAdmin)
	t.Cleanup(func() {
		resetWriteBudget(t, ctx, mono)
		resetWriteBudget(t, ctx, goAdmin)
	})
	token := accessToken(t, config, time.Now())
	start := time.Now().UTC().Add(-time.Minute)
	body := []byte(`{"amount":120.00,"period":"WEEKLY","startDate":"2020-01-01","categoryId":"00000000-0000-4000-8000-000000000301","thresholdWarning":70,"thresholdCritical":90,"scope":"CATEGORY_GLOBAL","currency":"USD"}`)
	monoCreate, err := requestMonolith(config.monolithURL, token, http.MethodPost, "/api/v1/budgets", body)
	if err != nil {
		t.Fatal(err)
	}
	goHandler := budgets.NewWriteHandler(budgets.NewWriteService(budgets.NewWriteRepository(goDB, goDB)), nil)
	goCreate, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPost, "POST /api/v1/budgets", "/api/v1/budgets", nil, body))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoCreate.status, monoCreate.body, goCreate.StatusCode, []byte(goCreate.Body))
	monoID, goID := writeResponseID(t, monoCreate.body), writeResponseID(t, []byte(goCreate.Body))
	assertBudgetRowsEqual(t, ctx, mono, monoID, goDB, goID)
	patchBody := []byte(`{"amount":175.00,"thresholdWarning":65,"thresholdCritical":85}`)
	monoUpdate, err := requestMonolith(config.monolithURL, token, http.MethodPatch, "/api/v1/budgets/"+monoID, patchBody)
	if err != nil {
		t.Fatal(err)
	}
	goUpdate, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPatch, "PATCH /api/v1/budgets/{id}", "/api/v1/budgets/"+goID, map[string]string{"id": goID}, patchBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoUpdate.status, monoUpdate.body, goUpdate.StatusCode, []byte(goUpdate.Body))
	assertBudgetRowsEqual(t, ctx, mono, monoID, goDB, goID)
	monoDelete, err := requestMonolith(config.monolithURL, token, http.MethodDelete, "/api/v1/budgets/"+monoID, nil)
	if err != nil {
		t.Fatal(err)
	}
	goDelete, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodDelete, "DELETE /api/v1/budgets/{id}", "/api/v1/budgets/"+goID, map[string]string{"id": goID}, nil))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoDelete.status, monoDelete.body, goDelete.StatusCode, []byte(goDelete.Body))
	if monoDelete.status != http.StatusOK || goDelete.StatusCode != http.StatusOK {
		t.Fatalf("budget delete status mono/go=%d/%d", monoDelete.status, goDelete.StatusCode)
	}
	if count := countBudgetAudits(t, ctx, mono, start); count != 3 {
		t.Fatalf("monolith budget audits=%d want 3", count)
	}
	if count := countBudgetAudits(t, ctx, goAdmin, start); count != 3 {
		t.Fatalf("Go budget audits=%d want 3", count)
	}
	t.Log("write parity cases: declared=3 executed=3 passed=3")
}

//nolint:funlen,gocyclo // The wallet CRUD flow compares sequential mutations against shared state in both databases.
func TestWriteParityWalletCRUD(t *testing.T) {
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
	name := fmt.Sprintf("Parity Write Wallet %d", time.Now().UnixNano())
	resetWriteWallet(t, ctx, mono, name)
	resetWriteWallet(t, ctx, goAdmin, name)
	t.Cleanup(func() {
		resetWriteWallet(t, ctx, mono, name)
		resetWriteWallet(t, ctx, goAdmin, name)
	})
	token := accessToken(t, config, time.Now())
	start := time.Now().UTC().Add(-time.Minute)
	body := []byte(fmt.Sprintf(`{"name":%q,"description":"Parity wallet fixture","currency":"USD","initialValue":15.25}`, name))
	monoCreate, err := requestMonolith(config.monolithURL, token, http.MethodPost, "/api/v1/wallets", body)
	if err != nil {
		t.Fatal(err)
	}
	goHandler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goDB, goDB)), nil)
	goCreate, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPost, "POST /api/v1/wallets", "/api/v1/wallets", nil, body))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoCreate.status, monoCreate.body, goCreate.StatusCode, []byte(goCreate.Body))
	monoID, goID := writeResponseID(t, monoCreate.body), writeResponseID(t, []byte(goCreate.Body))
	assertWalletRowsEqual(t, ctx, mono, monoID, goDB, goID)
	updateBody := []byte(`{"name":"Parity Updated Wallet","description":"Updated parity wallet"}`)
	monoUpdate, err := requestMonolith(config.monolithURL, token, http.MethodPatch, "/api/v1/wallets/"+monoID, updateBody)
	if err != nil {
		t.Fatal(err)
	}
	goUpdate, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPatch, "PATCH /api/v1/wallets/{id}", "/api/v1/wallets/"+goID, map[string]string{"id": goID}, updateBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoUpdate.status, monoUpdate.body, goUpdate.StatusCode, []byte(goUpdate.Body))
	assertWalletRowsEqual(t, ctx, mono, monoID, goDB, goID)
	openingPath := "/api/v1/wallets/" + monoID + "/opening-balance"
	goOpeningPath := "/api/v1/wallets/" + goID + "/opening-balance"
	openingBody := []byte(`{"amount":25.75}`)
	monoOpening, err := requestMonolith(config.monolithURL, token, http.MethodPut, openingPath, openingBody)
	if err != nil {
		t.Fatal(err)
	}
	goOpening, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPut, "PUT /api/v1/wallets/{id}/opening-balance", goOpeningPath, map[string]string{"id": goID}, openingBody))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoOpening.status, monoOpening.body, goOpening.StatusCode, []byte(goOpening.Body))
	assertWalletRowsEqual(t, ctx, mono, monoID, goDB, goID)
	monoDefault, err := requestMonolith(config.monolithURL, token, http.MethodPut, "/api/v1/wallets/"+monoID+"/default", nil)
	if err != nil {
		t.Fatal(err)
	}
	goDefault, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodPut, "PUT /api/v1/wallets/{id}/default", "/api/v1/wallets/"+goID+"/default", map[string]string{"id": goID}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if monoDefault.status != http.StatusNoContent || goDefault.StatusCode != monoDefault.status || len(monoDefault.body) != 0 || goDefault.Body != "" {
		t.Fatalf("default wallet response mono=%d %q Go=%d %q", monoDefault.status, monoDefault.body, goDefault.StatusCode, goDefault.Body)
	}
	assertWalletDefault(t, ctx, mono, monoID, goDB, goID)
	monoDelete, err := requestMonolith(config.monolithURL, token, http.MethodDelete, "/api/v1/wallets/"+monoID, nil)
	if err != nil {
		t.Fatal(err)
	}
	goDelete, err := goHandler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodDelete, "DELETE /api/v1/wallets/{id}", "/api/v1/wallets/"+goID, map[string]string{"id": goID}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if monoDelete.status != goDelete.StatusCode || monoDelete.status != http.StatusNoContent || len(monoDelete.body) != 0 || goDelete.Body != "" {
		t.Fatalf("wallet delete response mono=%d %q Go=%d %q", monoDelete.status, monoDelete.body, goDelete.StatusCode, goDelete.Body)
	}
	if count := countWalletAudits(t, ctx, mono, start); count != 5 {
		t.Fatalf("monolith wallet audits=%d want 5", count)
	}
	if count := countWalletAudits(t, ctx, goAdmin, start); count != 5 {
		t.Fatalf("Go wallet audits=%d want 5", count)
	}
	t.Log("write parity cases: declared=5 executed=5 passed=5")
}

func TestWriteParityWalletMemberRemoval(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono := openWriteParityPool(t, ctx, config.monolithDB)
	goDB := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	const walletID = "00000000-0000-4000-8000-000000000201"
	const memberID = "00000000-0000-4000-8000-000000000102"
	ensureParityMembership(t, ctx, mono, walletID, memberID)
	ensureParityMembership(t, ctx, goAdmin, walletID, memberID)
	token := accessToken(t, config, time.Now())
	path := "/api/v1/wallets/" + walletID + "/members/" + memberID
	monoAuditBefore := writeAuditCount(t, ctx, mono, "00000000-0000-4000-8000-000000000101", http.MethodDelete, path, "WALLETS")
	goAuditBefore := writeAuditCount(t, ctx, goAdmin, "00000000-0000-4000-8000-000000000101", http.MethodDelete, path, "WALLETS")
	monoResult, err := requestMonolith(config.monolithURL, token, http.MethodDelete, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goDB, goDB)), nil)
	goResult, err := handler.Handle(ctx, writeEvent(token, "parity-owner", http.MethodDelete, "DELETE /api/v1/wallets/{walletId}/members/{memberId}", path, map[string]string{"walletId": walletID, "memberId": memberID}, nil))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoResult.status, monoResult.body, goResult.StatusCode, []byte(goResult.Body))
	assertWriteAuditParity(t, ctx, mono, goAdmin, "00000000-0000-4000-8000-000000000101", http.MethodDelete, path, "WALLETS", http.StatusOK, monoAuditBefore, goAuditBefore)
	for label, pool := range map[string]*pgxpool.Pool{"monolith": mono, "Go": goAdmin} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid)`, walletID, memberID).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Fatalf("%s wallet member still exists after removal", label)
		}
		ensureParityMembership(t, ctx, pool, walletID, memberID)
	}
	t.Log("write parity cases: declared=1 executed=1 passed=1")
}

func writeEvent(token, subject, method, route, path string, params map[string]string, body []byte) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{RawPath: path, Body: string(body), PathParameters: params,
		Headers: map[string]string{"authorization": "Bearer " + token, "content-type": "application/json", "accept-language": "es"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: route, HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": subject, "token_use": "access"}}}}}
}

func assertGeneratedWriteParity(t *testing.T, monoStatus int, monoBody []byte, goStatus int, goBody []byte) {
	t.Helper()
	if monoStatus != goStatus {
		t.Fatalf("status differs: monolith=%d body=%s Go=%d body=%s", monoStatus, monoBody, goStatus, goBody)
	}
	if monoStatus == http.StatusNoContent {
		return
	}
	var mono, goValue any
	if err := json.Unmarshal(monoBody, &mono); err != nil {
		t.Fatalf("decode monolith response %s: %v", monoBody, err)
	}
	if err := json.Unmarshal(goBody, &goValue); err != nil {
		t.Fatalf("decode Go response %s: %v", goBody, err)
	}
	normalizeWriteEnvelope(mono)
	normalizeWriteEnvelope(goValue)
	if !reflect.DeepEqual(mono, goValue) {
		t.Fatalf("response envelopes differ:\nmonolith=%s\nGo=%s", monoBody, goBody)
	}
}

func resetWriteBudget(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM audit_records WHERE user_id='00000000-0000-4000-8000-000000000101' AND resource_type='BUDGETS'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM budgets WHERE user_id='00000000-0000-4000-8000-000000000101' AND scope='CATEGORY_GLOBAL' AND category_id='00000000-0000-4000-8000-000000000301' AND period='WEEKLY' AND start_date='2020-01-01'`); err != nil {
		t.Fatal(err)
	}
}

func resetWriteWallet(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM audit_records WHERE user_id='00000000-0000-4000-8000-000000000101' AND resource_type='WALLETS'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM wallet_users WHERE wallet_id IN (SELECT id FROM wallets WHERE name=$1)`, name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM wallets WHERE name=$1`, name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE wallet_users SET is_default=(wallet_id='00000000-0000-4000-8000-000000000201'::uuid) WHERE user_id='00000000-0000-4000-8000-000000000101'`); err != nil {
		t.Fatal(err)
	}
}

func normalizeWriteEnvelope(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if key == "timestamp" || key == "createdAt" || key == "updatedAt" || key == "id" || key == "recurringTransactionId" {
				delete(typed, key)
				continue
			}
			if key == "path" {
				if path, ok := child.(string); ok {
					typed[key] = normalizeWritePath(path)
				}
				continue
			}
			normalizeWriteEnvelope(child)
		}
	case []any:
		for _, child := range typed {
			normalizeWriteEnvelope(child)
		}
	}
}

func normalizeWritePath(path string) string {
	parts := strings.Split(path, "/")
	for index, part := range parts {
		if len(part) == 36 && part[8] == '-' && part[13] == '-' && part[18] == '-' && part[23] == '-' {
			parts[index] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

func writeResponseID(t *testing.T, body []byte) string {
	t.Helper()
	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.Data.ID == "" {
		t.Fatalf("response has no generated ID: %s", body)
	}
	return result.Data.ID
}

func assertBudgetRowsEqual(t *testing.T, ctx context.Context, first *pgxpool.Pool, firstID string, second *pgxpool.Pool, secondID string) {
	t.Helper()
	var firstRow, secondRow [8]string
	query := `SELECT coalesce(wallet_id::text,''),period::text,amount::text,currency::text,threshold_warning::text,threshold_critical::text,start_date::text,scope::text FROM budgets WHERE id=$1::uuid`
	if err := first.QueryRow(ctx, query, firstID).Scan(&firstRow[0], &firstRow[1], &firstRow[2], &firstRow[3], &firstRow[4], &firstRow[5], &firstRow[6], &firstRow[7]); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRow(ctx, query, secondID).Scan(&secondRow[0], &secondRow[1], &secondRow[2], &secondRow[3], &secondRow[4], &secondRow[5], &secondRow[6], &secondRow[7]); err != nil {
		t.Fatal(err)
	}
	if firstRow != secondRow {
		t.Fatalf("budget rows differ: monolith=%v Go=%v", firstRow, secondRow)
	}
}

func assertWalletRowsEqual(t *testing.T, ctx context.Context, first *pgxpool.Pool, firstID string, second *pgxpool.Pool, secondID string) {
	t.Helper()
	var firstRow, secondRow [7]string
	query := `SELECT name,description,currency::text,balance::text,initial_value::text,wu.role::text,wu.is_default::text FROM wallets w JOIN wallet_users wu ON wu.wallet_id=w.id WHERE w.id=$1::uuid AND wu.role='OWNER'`
	if err := first.QueryRow(ctx, query, firstID).Scan(&firstRow[0], &firstRow[1], &firstRow[2], &firstRow[3], &firstRow[4], &firstRow[5], &firstRow[6]); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRow(ctx, query, secondID).Scan(&secondRow[0], &secondRow[1], &secondRow[2], &secondRow[3], &secondRow[4], &secondRow[5], &secondRow[6]); err != nil {
		t.Fatal(err)
	}
	if firstRow != secondRow {
		t.Fatalf("wallet rows differ: monolith=%v Go=%v", firstRow, secondRow)
	}
}

func countBudgetAudits(t *testing.T, ctx context.Context, pool *pgxpool.Pool, since time.Time) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE resource_type='BUDGETS' AND created_at >= $1`, since).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func countWalletAudits(t *testing.T, ctx context.Context, pool *pgxpool.Pool, since time.Time) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE user_id='00000000-0000-4000-8000-000000000101' AND resource_type='WALLETS' AND created_at >= $1`, since).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func ensureParityMembership(t *testing.T, ctx context.Context, pool *pgxpool.Pool, walletID, userID string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO wallet_users (id,wallet_id,user_id,role,created_at,is_default) VALUES ('00000000-0000-4000-8000-000000000212',$1::uuid,$2::uuid,'MEMBER',now(),false) ON CONFLICT (wallet_id,user_id) DO NOTHING`, walletID, userID); err != nil {
		t.Fatal(err)
	}
}
