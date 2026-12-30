//go:build integration

package parity

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/diazzzdev/bflow-serverless/internal/recurringcrud"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRecurringCRUDMatchesMonolith(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDBURL, goDBURL, goAdminURL := os.Getenv("PARITY_DATABASE_URL"),
		os.Getenv("PARITY_WRITE_DATABASE_URL"), os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if monolithURL == "" || monolithDBURL == "" || goDBURL == "" || goAdminURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("isolated monolith, Go, and admin database URLs are required")
		}
		t.Skip("set isolated recurring CRUD parity URLs")
	}
	assertRecurringParityDatabase(t, monolithDBURL, "bflow_read_test", "db")
	assertRecurringParityDatabase(t, goDBURL, "bflow_go_rw", "db-go")
	assertRecurringParityDatabase(t, goAdminURL, "bflow_read_test", "db-go")
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("PARITY_ISSUER_URI, PARITY_CLIENT_ID, and PARITY_PRIVATE_KEY_PATH are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	ctx := context.Background()
	goPool := recurringParityPool(t, ctx, goDBURL)
	goAdmin := recurringParityPool(t, ctx, goAdminURL)
	monolithDB := recurringParityPool(t, ctx, monolithDBURL)
	service := recurringcrud.NewService(recurringcrud.NewRepository(goPool, goPool))
	handler := recurringcrud.NewHandler(service, nil)
	client := &http.Client{Timeout: 20 * time.Second}
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		t.Fatal(err)
	}
	todayTime := time.Now().In(location)
	today := time.Date(todayTime.Year(), todayTime.Month(), todayTime.Day(), 0, 0, 0, 0, location).Format("2006-01-02")
	prefix := fmt.Sprintf("Parity Q-B %d", time.Now().UnixNano())
	subject := fmt.Sprintf("parity-recurring-%d", time.Now().UnixNano())
	const outsiderSubject = "parity-outsider"
	replaceRecurringSubject(t, ctx, monolithDB, subject)
	replaceRecurringSubject(t, ctx, goAdmin, subject)
	clearRecurringQBFix(t, ctx, monolithDB, goAdmin)
	startBalance := recurringWalletBalance(t, ctx, monolithDB)
	goStartBalance := recurringWalletBalance(t, ctx, goAdmin)

	createBody := fmt.Sprintf(`{"title":%q,"description":"Recurring CRUD parity","amount":25.75,"walletId":"00000000-0000-4000-8000-000000000210","categoryId":"00000000-0000-4000-8000-000000000303","type":"EXPENSE","frequency":"MONTHLY","intervalValue":2,"startDate":%q}`, prefix, today)
	created := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
		http.MethodPost, "/api/v1/recurring", createBody)
	assertRecurringStatus(t, created, http.StatusOK)
	monolithID, goID := responseID(t, created.monolith.body), responseID(t, created.goResponse.Body)
	t.Cleanup(func() { cleanupRecurringQBFix(t, ctx, monolithDB, goAdmin, monolithID, goID) })
	assertRecurringJSONEqual(t, created.monolith.body, created.goResponse.Body, true)

	updatedTitle := prefix + " updated"
	updateBody := fmt.Sprintf(`{"title":%q,"description":"Updated schedule","amount":12.50,"walletId":"00000000-0000-4000-8000-000000000210","categoryId":"00000000-0000-4000-8000-000000000303","type":"EXPENSE","frequency":"WEEKLY","intervalValue":2,"startDate":%q,"endDate":%q}`, updatedTitle, today, businessDateOffset(t, today, 90))
	updated := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
		http.MethodPut, "/api/v1/recurring/"+monolithID, updateBody, "/api/v1/recurring/"+goID)
	assertRecurringStatus(t, updated, http.StatusOK)
	assertRecurringJSONEqual(t, updated.monolith.body, updated.goResponse.Body, true)
	assertRecurringRowsEqual(t, ctx, monolithDB, goAdmin, monolithID, goID)

	for _, request := range []struct {
		method string
		path   string
		body   string
		goPath string
	}{
		{method: http.MethodGet, path: "/api/v1/recurring"},
		{method: http.MethodGet, path: "/api/v1/recurring/wallet/00000000-0000-4000-8000-000000000210"},
		{method: http.MethodGet, path: "/api/v1/recurring/" + monolithID, body: "", goPath: "/api/v1/recurring/" + goID},
	} {
		goPath := request.path
		if request.goPath != "" {
			goPath = request.goPath
		}
		result := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
			request.method, request.path, request.body, goPath)
		assertRecurringStatus(t, result, http.StatusOK)
		assertRecurringJSONEqual(t, result.monolith.body, result.goResponse.Body, true)
	}

	for _, action := range []string{"deactivate", "activate"} {
		result := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
			http.MethodPatch, "/api/v1/recurring/"+monolithID+"/"+action, "", "/api/v1/recurring/"+goID+"/"+action)
		assertRecurringStatus(t, result, http.StatusOK)
	}
	for _, endDate := range []string{businessDateOffset(t, today, 120), ""} {
		body := `{"endDate":null}`
		if endDate != "" {
			body = fmt.Sprintf(`{"endDate":%q}`, endDate)
		}
		result := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
			http.MethodPatch, "/api/v1/recurring/"+monolithID+"/end-date", body, "/api/v1/recurring/"+goID+"/end-date")
		assertRecurringStatus(t, result, http.StatusNoContent)
	}
	assertRecurringRowsEqual(t, ctx, monolithDB, goAdmin, monolithID, goID)

	for _, access := range []struct {
		method, path string
	}{
		{method: http.MethodGet, path: "/api/v1/recurring/" + monolithID},
		{method: http.MethodGet, path: "/api/v1/recurring/wallet/00000000-0000-4000-8000-000000000210"},
	} {
		goPath := strings.Replace(access.path, monolithID, goID, 1)
		result := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, outsiderSubject,
			access.method, access.path, "", goPath)
		assertRecurringStatus(t, result, http.StatusForbidden)
	}

	if got := recurringWalletBalance(t, ctx, monolithDB); got != startBalance {
		t.Fatalf("monolith CRUD changed wallet balance: got %s, before %s", got, startBalance)
	}
	if got := recurringWalletBalance(t, ctx, goAdmin); got != goStartBalance {
		t.Fatalf("Go CRUD changed wallet balance: got %s, before %s", got, goStartBalance)
	}
	deleted := invokeRecurringBoth(t, ctx, client, monolithURL, handler, privateKey, issuer, clientID, subject,
		http.MethodDelete, "/api/v1/recurring/"+monolithID, "", "/api/v1/recurring/"+goID)
	assertRecurringStatus(t, deleted, http.StatusOK)
	assertRecurringCount(t, ctx, monolithDB, monolithID, 0)
	assertRecurringCount(t, ctx, goAdmin, goID, 0)
	assertRecurringMovementCount(t, ctx, monolithDB, prefix)
	assertRecurringMovementCount(t, ctx, goAdmin, prefix)
}

func clearRecurringQBFix(t *testing.T, ctx context.Context, pools ...*pgxpool.Pool) {
	t.Helper()
	for _, pool := range pools {
		if _, err := pool.Exec(ctx, `DELETE FROM recurring_transactions WHERE title LIKE 'Parity Q-B %'`); err != nil {
			t.Fatalf("clear prior Q-B parity recurring fixture: %v", err)
		}
	}
}

func cleanupRecurringQBFix(t *testing.T, ctx context.Context, monolithDB, goDB *pgxpool.Pool, monolithID, goID string) {
	t.Helper()
	for _, fixture := range []struct {
		pool *pgxpool.Pool
		id   string
	}{{monolithDB, monolithID}, {goDB, goID}} {
		if _, err := fixture.pool.Exec(ctx, `DELETE FROM recurring_transactions WHERE id=$1::uuid`, fixture.id); err != nil {
			t.Errorf("clean Q-B recurring fixture %s: %v", fixture.id, err)
		}
	}
}

func replaceRecurringSubject(t *testing.T, ctx context.Context, pool *pgxpool.Pool, subject string) {
	t.Helper()
	const recurringOwnerID = "00000000-0000-4000-8000-000000000107"
	var previous string
	if err := pool.QueryRow(ctx, `SELECT cognito_sub FROM users WHERE id=$1::uuid`, recurringOwnerID).Scan(&previous); err != nil {
		t.Fatalf("read recurring parity owner subject: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET cognito_sub=$1 WHERE id=$2::uuid`, subject, recurringOwnerID); err != nil {
		t.Fatalf("set recurring parity owner subject: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `UPDATE users SET cognito_sub=$1 WHERE id=$2::uuid`, previous, recurringOwnerID); err != nil {
			t.Errorf("restore recurring parity owner subject: %v", err)
		}
	})
}

type recurringInvocation struct {
	monolith   recurringHTTPResponse
	goResponse events.APIGatewayV2HTTPResponse
}

type recurringHTTPResponse struct {
	status int
	body   string
}

func invokeRecurringBoth(t *testing.T, ctx context.Context, client *http.Client, base string, handler *recurringcrud.Handler,
	privateKey []byte, issuer, clientID, subject, method, monolithPath, body string, goPath ...string) recurringInvocation {
	t.Helper()
	goRequestPath := monolithPath
	if len(goPath) > 0 {
		goRequestPath = goPath[0]
	}
	token, err := SignAccessToken(privateKey, issuer, subject, clientID, time.Now())
	if err != nil {
		t.Fatalf("sign recurring parity access token: %v", err)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+monolithPath, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create monolith recurring request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept-Language", "en")
	request.Header.Set("X-Forwarded-For", parityTestSourceIP(method, monolithPath, subject))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	monolithResponse, err := client.Do(request)
	if err != nil {
		t.Fatalf("call isolated monolith recurring API: %v", err)
	}
	monolithBody, err := io.ReadAll(monolithResponse.Body)
	_ = monolithResponse.Body.Close()
	if err != nil {
		t.Fatalf("read monolith recurring response: %v", err)
	}
	routeKey, parameters := recurringRoute(method, goRequestPath)
	goResponse, err := handler.Handle(ctx, events.APIGatewayV2HTTPRequest{
		RawPath: goRequestPath, Body: body, Headers: map[string]string{"accept-language": "en"}, PathParameters: parameters,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: routeKey,
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: goRequestPath},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": subject, "token_use": "access", "client_id": clientID},
			}},
		},
	})
	if err != nil {
		t.Fatalf("call Go recurring handler: %v", err)
	}
	return recurringInvocation{monolith: recurringHTTPResponse{status: monolithResponse.StatusCode, body: string(monolithBody)}, goResponse: goResponse}
}

func recurringRoute(method, path string) (string, map[string]string) {
	const base = "/api/v1/recurring"
	if path == base {
		return method + " " + base, nil
	}
	if strings.HasPrefix(path, base+"/wallet/") {
		return "GET " + base + "/wallet/{walletId}", map[string]string{"walletId": strings.TrimPrefix(path, base+"/wallet/")}
	}
	for _, suffix := range []string{"activate", "deactivate", "end-date"} {
		ending := "/" + suffix
		if strings.HasSuffix(path, ending) {
			id := strings.TrimSuffix(strings.TrimPrefix(path, base+"/"), ending)
			return method + " " + base + "/{id}" + ending, map[string]string{"id": id}
		}
	}
	return method + " " + base + "/{id}", map[string]string{"id": strings.TrimPrefix(path, base+"/")}
}

func assertRecurringStatus(t *testing.T, result recurringInvocation, want int) {
	t.Helper()
	if result.monolith.status != want || result.goResponse.StatusCode != want {
		t.Fatalf("recurring status differs from expected %d: monolith=%d Go=%d; monolith body=%s Go body=%s",
			want, result.monolith.status, result.goResponse.StatusCode, result.monolith.body, result.goResponse.Body)
	}
}

func assertRecurringJSONEqual(t *testing.T, monolithBody, goBody string, normalizeIDs bool) {
	t.Helper()
	var monolithValue, goValue any
	if err := json.Unmarshal([]byte(monolithBody), &monolithValue); err != nil {
		t.Fatalf("decode monolith recurring JSON: %v; body=%s", err, monolithBody)
	}
	if err := json.Unmarshal([]byte(goBody), &goValue); err != nil {
		t.Fatalf("decode Go recurring JSON: %v; body=%s", err, goBody)
	}
	if normalizeIDs {
		monolithValue, goValue = normalizeRecurringValue(monolithValue), normalizeRecurringValue(goValue)
	}
	if !reflect.DeepEqual(monolithValue, goValue) {
		monolithJSON, _ := json.Marshal(monolithValue)
		goJSON, _ := json.Marshal(goValue)
		t.Fatalf("recurring JSON differs: monolith=%s Go=%s", monolithJSON, goJSON)
	}
}

func normalizeRecurringValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		delete(typed, "id")
	case []any:
		for _, item := range typed {
			normalizeRecurringValue(item)
		}
		sort.Slice(typed, func(left, right int) bool {
			return typed[left].(map[string]any)["title"].(string) < typed[right].(map[string]any)["title"].(string)
		})
	}
	return value
}

func responseID(t *testing.T, body string) string {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(body), &value); err != nil {
		t.Fatalf("decode recurring response ID: %v; body=%s", err, body)
	}
	id, ok := value["id"].(string)
	if !ok || id == "" {
		t.Fatalf("recurring response has no id: %s", body)
	}
	return id
}

func assertRecurringRowsEqual(t *testing.T, ctx context.Context, monolithDB, goAdmin *pgxpool.Pool, monolithID, goID string) {
	t.Helper()
	monolithRow := recurringRow(t, ctx, monolithDB, monolithID)
	goRow := recurringRow(t, ctx, goAdmin, goID)
	if !reflect.DeepEqual(monolithRow, goRow) {
		t.Fatalf("recurring database rows differ: monolith=%v Go=%v", monolithRow, goRow)
	}
}

func recurringRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) []any {
	t.Helper()
	var title, amount, kind, frequency, start, next, wallet string
	var end *string
	var interval int
	var active bool
	var category *string
	err := pool.QueryRow(ctx, `SELECT title,amount::text,type,frequency,interval_value,start_date::text,
		end_date::text,next_execution_date::text,active,wallet_id::text,category_id::text
		FROM recurring_transactions WHERE id=$1::uuid`, id).Scan(&title, &amount, &kind, &frequency, &interval,
		&start, &end, &next, &active, &wallet, &category)
	if err != nil {
		t.Fatalf("read recurring database row: %v", err)
	}
	return []any{title, amount, kind, frequency, interval, start, end, next, active, wallet, category}
}

func recurringWalletBalance(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var balance string
	if err := pool.QueryRow(ctx, "SELECT balance::text FROM wallets WHERE id='00000000-0000-4000-8000-000000000210'").Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}

func assertRecurringCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string, want int) {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM recurring_transactions WHERE id=$1::uuid", id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("recurring row count = %d, want %d", count, want)
	}
}

func assertRecurringMovementCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, title string) {
	t.Helper()
	for _, table := range []string{"expenses", "incomes"} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE title LIKE $1", title+"%").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("recurring CRUD wrote %d rows to %s", count, table)
		}
	}
}

func businessDateOffset(t *testing.T, value string, days int) string {
	t.Helper()
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatal(err)
	}
	return date.AddDate(0, 0, days).Format("2006-01-02")
}

func recurringParityPool(t *testing.T, ctx context.Context, connection string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, connection)
	if err != nil {
		t.Fatalf("open isolated recurring parity database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func assertRecurringParityDatabase(t *testing.T, rawURL, username, hostname string) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" ||
		parsed.User.Username() != username || parsed.Hostname() != hostname || strings.TrimPrefix(parsed.Path, "/") != "bflow_read_parity" {
		t.Fatalf("recurring parity requires the isolated %s PostgreSQL service with database bflow_read_parity", hostname)
	}
}
