//go:build integration

package parity

import (
	"context"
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
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/budgets"
	"github.com/diazzzdev/bflow-serverless/internal/categories"
	"github.com/diazzzdev/bflow-serverless/internal/dashboard"
	"github.com/diazzzdev/bflow-serverless/internal/files"
	"github.com/diazzzdev/bflow-serverless/internal/notifications"
	"github.com/diazzzdev/bflow-serverless/internal/plans"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/diazzzdev/bflow-serverless/internal/transfers"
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
		transfers    bool
		plans        bool
		files        bool
		budgets      bool
		dashboard    bool
		subject      string
	}{
		{name: "categories", path: "/api/v1/categories", subject: "parity-owner"},
		{name: "plan list", path: "/api/v1/plans", plans: true, subject: "parity-owner"},
		{name: "plan detail", path: "/api/v1/plans/00000000-0000-4000-8000-000000001101", plans: true, subject: "parity-owner"},
		{name: "transfer list", path: "/api/v1/tranfers", query: "page=0&size=20", transfers: true, subject: "parity-owner"},
		{name: "transfer detail owned", path: "/api/v1/tranfers/00000000-0000-4000-8000-000000000601", transfers: true, subject: "parity-owner"},
		{name: "transfer detail hides another owner", path: "/api/v1/tranfers/00000000-0000-4000-8000-000000000601", transfers: true, subject: "parity-outsider"},
		{name: "transfer wallet list", path: "/api/v1/tranfers/wallet/00000000-0000-4000-8000-000000000201", query: "page=0&size=20", transfers: true, subject: "parity-owner"},
		{name: "transfer wallet list hides other users", path: "/api/v1/tranfers/wallet/00000000-0000-4000-8000-000000000201", query: "page=0&size=20", transfers: true, subject: "parity-outsider"},
		{name: "stored file download", path: "/api/v1/files/00000000-0000-4000-8000-000000001199/download", files: true, subject: "parity-owner"},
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
			monolithRequest.Header.Set("X-Forwarded-For", parityTestSourceIP(http.MethodGet, requestPath, test.subject))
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
			} else if test.plans {
				repository := plans.NewRepository(pool)
				service := plans.NewService(repository)
				handler := plans.NewHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if test.transfers {
				repository := transfers.NewReadRepository(pool)
				resolveUser := func(ctx context.Context, subject string) (string, error) {
					return authz.ResolveUserID(ctx, pool, subject, authz.TransfersHistory)
				}
				service := transfers.NewReadService(repository, resolveUser)
				handler := transfers.NewReadHandler(service, nil)
				goResponse, err = handler.Handle(context.Background(), request)
			} else if test.files {
				awsConfig := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local-only", "local-only", "")}
				presignClient := effects.NewS3PresignClient(awsConfig)
				if endpoint := os.Getenv("PARITY_S3_ENDPOINT"); endpoint != "" {
					client := s3.NewFromConfig(awsConfig, func(options *s3.Options) {
						options.BaseEndpoint = aws.String(endpoint)
					})
					presignClient = s3.NewPresignClient(client)
				}
				presigner := effects.NewS3Adapter(presignClient, "bflow-parity-unused")
				service := files.NewService(files.NewRepository(pool), parityFilePresigner{adapter: presigner}, nil, nil, 15*time.Minute)
				handler := files.NewHandler(service, nil)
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
			if test.files {
				monolithExpiry, monolithURL := normalizeDownloadResponse(t, monolithJSON)
				goExpiry, goURL := normalizeDownloadResponse(t, goJSON)
				if monolithURL.Scheme != goURL.Scheme || monolithURL.Host != goURL.Host || monolithURL.EscapedPath() != goURL.EscapedPath() {
					t.Fatalf("presigned S3 target differs: monolith=%s Go=%s", monolithURL.Redacted(), goURL.Redacted())
				}
				if difference := monolithExpiry.Sub(goExpiry); difference < -3*time.Second || difference > 3*time.Second {
					t.Fatalf("presigned URL expiry differs: monolith=%s Go=%s", monolithExpiry, goExpiry)
				}
			}
			if strings.HasPrefix(test.path, "/api/v1/budgets/wallet/") && !strings.HasSuffix(test.path, "/summary") {
				normalizeUnorderedBudgetRows(monolithJSON)
				normalizeUnorderedBudgetRows(goJSON)
			}
			if test.path == "/api/v1/wallets/"+qDParityWalletID+"/members" {
				normalizeUnorderedMembers(monolithJSON)
				normalizeUnorderedMembers(goJSON)
			}
			if !reflect.DeepEqual(monolithJSON, goJSON) {
				monolithBody, _ := json.Marshal(monolithJSON)
				goBody, _ := json.Marshal(goJSON)
				t.Fatalf("JSON differs\nmonolith: %s\nGo:       %s", monolithBody, goBody)
			}
		})
	}
}

type parityFilePresigner struct{ adapter *effects.S3Adapter }

func (presigner parityFilePresigner) PresignUpload(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	request, err := presigner.adapter.PresignUpload(ctx, key, contentType, ttl)
	return request.URL, err
}

func (presigner parityFilePresigner) PresignDownload(ctx context.Context, key, disposition string, ttl time.Duration) (string, error) {
	request, err := presigner.adapter.PresignDownloadAttachment(ctx, key, disposition, ttl)
	return request.URL, err
}

func normalizeDownloadResponse(t *testing.T, response map[string]any) (time.Time, *url.URL) {
	t.Helper()
	data, ok := response["data"].(map[string]any)
	if !ok {
		t.Fatalf("download response has no data object: %#v", response)
	}
	value, ok := data["downloadUrl"].(string)
	if !ok {
		t.Fatalf("download response has no URL: %#v", data)
	}
	parsed, err := url.Parse(value)
	if err != nil {
		t.Fatalf("parse presigned download URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("response-content-disposition") != `attachment; filename="Parity Receipt _Q-A_.pdf"` {
		t.Fatalf("download URL has unexpected content disposition: %q", query.Get("response-content-disposition"))
	}
	if query.Get("X-Amz-Expires") != "900" {
		t.Fatalf("download URL has unexpected expiration: %q", query.Get("X-Amz-Expires"))
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, data["expiresAt"].(string))
	if err != nil {
		t.Fatalf("parse download expiration: %v", err)
	}
	delete(data, "downloadUrl")
	delete(data, "expiresAt")
	return expiresAt, parsed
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

func normalizeUnorderedMembers(response map[string]any) {
	members, ok := response["data"].([]any)
	if !ok {
		return
	}
	sort.SliceStable(members, func(left, right int) bool {
		leftID := members[left].(map[string]any)["id"].(string)
		rightID := members[right].(map[string]any)["id"].(string)
		return leftID < rightID
	})
}

func readAPIRouteMetadata(path string) (string, map[string]string) {
	switch path {
	case "/api/v1/categories":
		return "GET /api/v1/categories", nil
	case "/api/v1/plans":
		return "GET /api/v1/plans", nil
	case "/api/v1/tranfers":
		return "GET /api/v1/tranfers", nil
	case "/api/v1/dashboard/balance", "/api/v1/dashboard/averages",
		"/api/v1/dashboard/recent-activity", "/api/v1/dashboard/budgets-health",
		"/api/v1/wallets", "/api/v1/transactions", "/api/v1/budgets",
		"/api/v1/notifications", "/api/v1/notifications/unread-count":
		return "GET " + path, nil
	}
	if strings.HasPrefix(path, "/api/v1/plans/") {
		id := strings.TrimPrefix(path, "/api/v1/plans/")
		return "GET /api/v1/plans/{id}", map[string]string{"id": id}
	}
	if strings.HasPrefix(path, "/api/v1/tranfers/") && !strings.HasPrefix(path, "/api/v1/tranfers/wallet/") {
		id := strings.TrimPrefix(path, "/api/v1/tranfers/")
		return "GET /api/v1/tranfers/{id}", map[string]string{"id": id}
	}
	if strings.HasPrefix(path, "/api/v1/files/") && strings.HasSuffix(path, "/download") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/files/"), "/download")
		return "GET /api/v1/files/{id}/download", map[string]string{"id": id}
	}
	if strings.HasPrefix(path, "/api/v1/tranfers/wallet/") {
		id := strings.TrimPrefix(path, "/api/v1/tranfers/wallet/")
		return "GET /api/v1/tranfers/wallet/{walletId}", map[string]string{"walletId": id}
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
