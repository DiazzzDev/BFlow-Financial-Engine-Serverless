//go:build integration

package parity

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/budgets"
	"github.com/diazzzdev/bflow-serverless/internal/categories"
	"github.com/diazzzdev/bflow-serverless/internal/dashboard"
	"github.com/diazzzdev/bflow-serverless/internal/notifications"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/diazzzdev/bflow-serverless/internal/wallets"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadAPIEndpointsMatchMonolith(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	databaseURL := os.Getenv("PARITY_DATABASE_URL")
	issuer := os.Getenv("PARITY_ISSUER_URI")
	clientID := os.Getenv("PARITY_CLIENT_ID")
	keyPath := os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if baseURL == "" || databaseURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("MONOLITH_BASE_URL and PARITY_DATABASE_URL are required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set MONOLITH_BASE_URL and PARITY_DATABASE_URL to run read API parity tests")
	}
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("PARITY_ISSUER_URI, PARITY_CLIENT_ID, and PARITY_PRIVATE_KEY_PATH are required")
	}

	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("open parity database pool: %v", err)
	}
	defer pool.Close()

	client := &http.Client{Timeout: 10 * time.Second}
	tests := []struct {
		name         string
		path         string
		query        string
		transactions bool
		budgets      bool
		dashboard    bool
		subject      string
	}{
		{name: "categories", path: "/api/v1/categories", subject: "parity-owner"},
		{name: "dashboard balance", path: "/api/v1/dashboard/balance", dashboard: true, subject: "parity-owner"},
		{name: "dashboard balance wallet filter", path: "/api/v1/dashboard/balance", query: "walletId=00000000-0000-4000-8000-000000000201", dashboard: true, subject: "parity-owner"},
		{name: "dashboard averages", path: "/api/v1/dashboard/averages", dashboard: true, subject: "parity-owner"},
		{name: "dashboard recent activity", path: "/api/v1/dashboard/recent-activity", dashboard: true, subject: "parity-owner"},
		{name: "dashboard filtered recent activity", path: "/api/v1/dashboard/recent-activity", query: "type=EXPENSE&query=Groceries&limit=1", dashboard: true, subject: "parity-owner"},
		{name: "dashboard budgets health", path: "/api/v1/dashboard/budgets-health", dashboard: true, subject: "parity-owner"},
		{name: "wallet list", path: "/api/v1/wallets", subject: "parity-owner"},
		{name: "wallet detail", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201", subject: "parity-owner"},
		{name: "wallet info", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/info", subject: "parity-owner"},
		{name: "wallet expenses", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/expenses", query: "page=0&size=1", subject: "parity-owner"},
		{name: "wallet incomes", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/incomes", query: "page=0&size=1", subject: "parity-owner"},
		{name: "wallet members", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/members", subject: "parity-owner"},
		{name: "wallet unauthorized member", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201", subject: "parity-outsider"},
		{name: "wallet absent or deleted", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000299", subject: "parity-outsider"},
		{name: "wallet inactive account", path: "/api/v1/wallets", subject: "parity-suspended"},
		{name: "dashboard balance unauthorized wallet", path: "/api/v1/dashboard/balance", query: "walletId=00000000-0000-4000-8000-000000000202", dashboard: true, subject: "parity-owner"},
		{name: "global transaction history", path: "/api/v1/transactions", query: "page=0&size=20", transactions: true, subject: "parity-owner"},
		{name: "global income history", path: "/api/v1/transactions", query: "type=INCOME&page=0&size=1", transactions: true, subject: "parity-owner"},
		{name: "wallet transfer history", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/transactions", query: "type=TRANSFER&page=0&size=1", transactions: true, subject: "parity-owner"},
		{name: "transaction wallet unauthorized", path: "/api/v1/wallets/00000000-0000-4000-8000-000000000201/transactions", transactions: true, subject: "parity-outsider"},
		{name: "budget list", path: "/api/v1/budgets", query: "page=0&size=20", budgets: true, subject: "parity-owner"},
		{name: "budget detail", path: "/api/v1/budgets/00000000-0000-4000-8000-000000000701/detail", budgets: true, subject: "parity-owner"},
		{name: "wallet budgets", path: "/api/v1/budgets/wallet/00000000-0000-4000-8000-000000000201", budgets: true, subject: "parity-owner"},
		{name: "budget status", path: "/api/v1/budgets/00000000-0000-4000-8000-000000000701/status", budgets: true, subject: "parity-owner"},
		{name: "wallet budgets summary", path: "/api/v1/budgets/wallet/00000000-0000-4000-8000-000000000201/summary", budgets: true, subject: "parity-owner"},
		{name: "budget detail not owned", path: "/api/v1/budgets/00000000-0000-4000-8000-000000000702/detail", budgets: true, subject: "parity-owner"},
		{name: "budget status absent", path: "/api/v1/budgets/00000000-0000-4000-8000-000000000799/status", budgets: true, subject: "parity-owner"},
		{name: "wallet budgets unauthorized", path: "/api/v1/budgets/wallet/00000000-0000-4000-8000-000000000202", budgets: true, subject: "parity-owner"},
		{name: "wallet budgets absent", path: "/api/v1/budgets/wallet/00000000-0000-4000-8000-000000000299", budgets: true, subject: "parity-owner"},
		{name: "notifications", path: "/api/v1/notifications", subject: "parity-owner"},
		{name: "notification unread count", path: "/api/v1/notifications/unread-count", subject: "parity-owner"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token, err := SignAccessToken(privateKey, issuer, test.subject, clientID, time.Now())
			if err != nil {
				t.Fatalf("sign synthetic access token: %v", err)
			}
			requestPath := test.path
			if test.query != "" {
				requestPath += "?" + test.query
			}
			monolithRequest, err := http.NewRequest(http.MethodGet, baseURL+requestPath, nil)
			if err != nil {
				t.Fatalf("create monolith request: %v", err)
			}
			monolithRequest.Header.Set("Authorization", "Bearer "+token)
			monolithRequest.Header.Set("Accept-Language", "en")
			monolithResponse, err := client.Do(monolithRequest)
			if err != nil {
				t.Fatalf("call monolith: %v", err)
			}
			defer monolithResponse.Body.Close()

			claims := map[string]string{
				"sub":       test.subject,
				"token_use": "access",
				"client_id": clientID,
			}
			routeKey, pathParameters := readAPIRouteMetadata(test.path)
			request := events.APIGatewayV2HTTPRequest{
				RawPath:        test.path,
				RawQueryString: test.query,
				PathParameters: pathParameters,
				Headers:        map[string]string{"accept-language": "en"},
				RequestContext: events.APIGatewayV2HTTPRequestContext{
					RouteKey: routeKey,
					HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{
						Method: http.MethodGet,
						Path:   test.path,
					},
					Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
						JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
							Claims: claims,
						},
					},
				},
			}
			var goResponse events.APIGatewayV2HTTPResponse
			if test.name == "categories" {
				repository := categories.NewRepository(pool)
				service := categories.NewService(repository)
				handler := categories.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if strings.HasPrefix(test.path, "/api/v1/notifications") {
				repository := notifications.NewRepository(pool)
				resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, operation)
				}
				service := notifications.NewService(repository, resolveUser)
				handler := notifications.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if test.transactions {
				repository := transactions.NewRepository(pool)
				resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, operation)
				}
				requireWalletMember := func(ctx context.Context, userID, walletID string) error {
					return authz.RequireWalletMember(ctx, pool, userID, walletID)
				}
				service := transactions.NewService(repository, resolveUser, requireWalletMember)
				handler := transactions.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if test.budgets {
				repository := budgets.NewRepository(pool)
				resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, operation)
				}
				requireWalletMember := func(ctx context.Context, userID, walletID string) error {
					return authz.RequireWalletMember(ctx, pool, userID, walletID)
				}
				service := budgets.NewService(repository, resolveUser, requireWalletMember)
				handler := budgets.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if test.dashboard {
				repository := dashboard.NewRepository(pool)
				resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, operation)
				}
				requireWalletMember := func(ctx context.Context, userID, walletID string) error {
					return authz.RequireWalletMember(ctx, pool, userID, walletID)
				}
				service := dashboard.NewService(repository, resolveUser, requireWalletMember)
				handler := dashboard.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else {
				repository := wallets.NewRepository(pool)
				activityRepository := wallets.NewActivityRepository(pool)
				resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, operation)
				}
				requireWalletMember := func(ctx context.Context, userID, walletID string) error {
					return authz.RequireWalletMember(ctx, pool, userID, walletID)
				}
				service := wallets.NewService(repository, activityRepository, resolveUser, requireWalletMember)
				handler := wallets.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			}
			if err != nil {
				t.Fatalf("call Go handler: %v", err)
			}
			if goResponse.StatusCode != monolithResponse.StatusCode {
				t.Fatalf("HTTP status differs: monolith=%d Go=%d", monolithResponse.StatusCode, goResponse.StatusCode)
			}

			var monolithJSON map[string]any
			if err := json.NewDecoder(monolithResponse.Body).Decode(&monolithJSON); err != nil {
				t.Fatalf("decode monolith response: %v", err)
			}
			var goJSON map[string]any
			if err := json.Unmarshal([]byte(goResponse.Body), &goJSON); err != nil {
				t.Fatalf("decode Go response: %v", err)
			}
			delete(monolithJSON, "timestamp")
			delete(goJSON, "timestamp")
			if strings.HasPrefix(test.path, "/api/v1/budgets/wallet/") && !strings.HasSuffix(test.path, "/summary") {
				normalizeUnorderedBudgetRows(monolithJSON)
				normalizeUnorderedBudgetRows(goJSON)
			}
			if !reflect.DeepEqual(monolithJSON, goJSON) {
				monolithBody, _ := json.Marshal(monolithJSON)
				goBody, _ := json.Marshal(goJSON)
				t.Fatalf("JSON differs\nmonolith: %s\nGo:       %s", monolithBody, goBody)
			}
		})
	}
}

func normalizeUnorderedBudgetRows(response map[string]any) {
	rows, ok := response["data"].([]any)
	if !ok {
		return
	}
	sort.SliceStable(rows, func(left, right int) bool {
		leftID := rows[left].(map[string]any)["id"].(string)
		rightID := rows[right].(map[string]any)["id"].(string)
		return leftID < rightID
	})
}

func readAPIRouteMetadata(path string) (string, map[string]string) {
	switch path {
	case "/api/v1/categories":
		return "GET /api/v1/categories", nil
	case "/api/v1/dashboard/balance", "/api/v1/dashboard/averages",
		"/api/v1/dashboard/recent-activity", "/api/v1/dashboard/budgets-health",
		"/api/v1/wallets", "/api/v1/transactions", "/api/v1/budgets",
		"/api/v1/notifications", "/api/v1/notifications/unread-count":
		return "GET " + path, nil
	}

	if strings.HasPrefix(path, "/api/v1/wallets/") && strings.HasSuffix(path, "/transactions") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/wallets/"), "/transactions")
		return "GET /api/v1/wallets/{walletId}/transactions", map[string]string{"walletId": id}
	}
	if strings.HasPrefix(path, "/api/v1/wallets/") {
		parts := strings.Split(strings.TrimPrefix(path, "/api/v1/wallets/"), "/")
		key := "GET /api/v1/wallets/{id}"
		if len(parts) == 2 {
			key += "/" + parts[1]
		}
		return key, map[string]string{"id": parts[0]}
	}
	if strings.HasPrefix(path, "/api/v1/budgets/wallet/") {
		value := strings.TrimPrefix(path, "/api/v1/budgets/wallet/")
		id := strings.TrimSuffix(value, "/summary")
		key := "GET /api/v1/budgets/wallet/{walletId}"
		if strings.HasSuffix(value, "/summary") {
			key += "/summary"
		}
		return key, map[string]string{"walletId": id}
	}
	if strings.HasPrefix(path, "/api/v1/budgets/") {
		parts := strings.Split(strings.TrimPrefix(path, "/api/v1/budgets/"), "/")
		return "GET /api/v1/budgets/{id}/" + parts[1], map[string]string{"id": parts[0]}
	}
	return "", nil
}
