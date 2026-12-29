//go:build integration

package parity

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/gmail"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	gmailParitySubject  = "parity-owner"
	gmailParityClientID = "isolated-gmail-client"
	gmailParitySecret   = "isolated-gmail-secret"
	gmailParityFrontend = "http://localhost:5173"
	gmailParityUserID   = "00000000-0000-4000-8000-000000000101"
)

type gmailParityCipher struct{}

func (gmailParityCipher) Encrypt(context.Context, string) (string, error) { return "ciphertext", nil }
func (gmailParityCipher) Decrypt(context.Context, string) (string, error) {
	return "refresh-token", nil
}

type gmailParityQueue struct{}

func (gmailParityQueue) Send(context.Context, gmail.ImportMessage) error { return nil }

type gmailHTTPResult struct {
	status  int
	body    string
	headers http.Header
}

func TestGmailRoutesMatchMonolithForDisconnectedAccount(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDatabaseURL := os.Getenv("PARITY_DATABASE_URL")
	goDatabaseURL := os.Getenv("PARITY_WRITE_DATABASE_URL")
	goAdminDatabaseURL := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if monolithURL == "" || monolithDatabaseURL == "" || goDatabaseURL == "" || goAdminDatabaseURL == "" || issuer == "" || clientID == "" || keyPath == "" {
		t.Skip("isolated monolith, Gmail databases, and JWT signing configuration are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated signing key: %v", err)
	}
	ctx := context.Background()
	goPool := openGmailParityPool(t, ctx, goDatabaseURL)
	goAdmin := openGmailParityPool(t, ctx, goAdminDatabaseURL)
	monolithDB := openGmailParityPool(t, ctx, monolithDatabaseURL)
	beforeMonolith := gmailOAuthStateCount(t, ctx, monolithDB)
	beforeGo := gmailOAuthStateCount(t, ctx, goAdmin)
	service := gmail.NewService(gmail.NewRepository(goPool), gmail.NewOAuthClient(gmail.NewRepository(goPool), gmailParityCipher{}, gmail.OAuthConfig{
		ClientID: gmailParityClientID, ClientSecret: gmailParitySecret, APIBaseURL: monolithURL, FrontendURL: gmailParityFrontend,
	}, nil), gmail.NewGoogleAPIClient(nil, ""), gmailParityQueue{}, nil)
	handler := gmail.NewHandler(service, goPool, nil)
	accessToken, err := SignAccessToken(privateKey, issuer, gmailParitySubject, clientID, time.Now())
	if err != nil {
		t.Fatalf("sign isolated access token: %v", err)
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/integrations/gmail/status", ""},
		{http.MethodGet, "/api/v1/integrations/gmail/imports", ""},
		{http.MethodGet, "/api/v1/integrations/gmail/connect", ""},
		{http.MethodGet, "/api/v1/integrations/gmail/callback?error=access_denied", ""},
		{http.MethodPost, "/api/v1/integrations/gmail/sync", `{"lookbackDays":1,"maxMessages":100,"dryRun":true}`},
		{http.MethodDelete, "/api/v1/integrations/gmail", ""},
	} {
		monolith, goResult := invokeGmailRoute(t, ctx, client, monolithURL, handler, accessToken, route.method, route.path, route.body, gmailParitySubject, clientID)
		if route.method == http.MethodGet && strings.HasSuffix(route.path, "/connect") {
			if monolith.status != goResult.StatusCode {
				t.Fatalf("Gmail connect status differs: monolith=%d Go=%d", monolith.status, goResult.StatusCode)
			}
			assertGmailAuthorizationURLParity(t, monolith.body, goResult.Body)
			continue
		}
		if monolith.status != goResult.StatusCode {
			t.Fatalf("Gmail %s %s status differs: monolith=%d Go=%d; monolith=%s Go=%s", route.method, route.path, monolith.status, goResult.StatusCode, monolith.body, goResult.Body)
		}
		if route.method == http.MethodGet && strings.Contains(route.path, "/callback") {
			goLocation := ""
			for name, value := range goResult.Headers {
				if strings.EqualFold(name, "location") {
					goLocation = value
					break
				}
			}
			if monolith.headers.Get("Location") != goLocation {
				t.Fatalf("Gmail callback redirect differs: monolith=%q Go=%q", monolith.headers.Get("Location"), goLocation)
			}
			continue
		}
		if route.method == http.MethodDelete {
			if monolith.body != goResult.Body || goResult.Body != "" {
				t.Fatalf("Gmail disconnect body differs: monolith=%q Go=%q", monolith.body, goResult.Body)
			}
			continue
		}
		assertGmailJSONParity(t, route.path, monolith.body, goResult.Body)
	}
	if after := gmailOAuthStateCount(t, ctx, monolithDB); after != beforeMonolith+1 {
		t.Fatalf("monolith connect created %d OAuth states, want 1", after-beforeMonolith)
	}
	if after := gmailOAuthStateCount(t, ctx, goAdmin); after != beforeGo+1 {
		t.Fatalf("Go connect created %d OAuth states, want 1", after-beforeGo)
	}
}

func invokeGmailRoute(t *testing.T, ctx context.Context, client *http.Client, baseURL string, handler *gmail.Handler,
	token, method, monolithPath, body, subject, clientID string) (gmailHTTPResult, events.APIGatewayV2HTTPResponse) {
	t.Helper()
	path, rawQuery, _ := strings.Cut(monolithPath, "?")
	request, err := http.NewRequestWithContext(ctx, method, baseURL+monolithPath, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept-Language", "en")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("call isolated monolith Gmail %s: %v", monolithPath, err)
	}
	responseBody, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatalf("read monolith Gmail response: %v", err)
	}
	goPath := strings.Replace(path, "/api/v1/", "/api/v2/", 1)
	goResponse, err := handler.Handle(ctx, events.APIGatewayV2HTTPRequest{
		RawPath: goPath, RawQueryString: rawQuery, Body: body, Headers: map[string]string{"accept-language": "en"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: method + " " + goPath,
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: goPath},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": subject, "token_use": "access", "client_id": clientID},
			}},
		},
	})
	if err != nil {
		t.Fatalf("call Go Gmail handler %s: %v", goPath, err)
	}
	return gmailHTTPResult{status: response.StatusCode, body: string(responseBody), headers: response.Header}, goResponse
}

func assertGmailJSONParity(t *testing.T, path, monolithBody, goBody string) {
	t.Helper()
	var monolithValue, goValue any
	if err := json.Unmarshal([]byte(monolithBody), &monolithValue); err != nil {
		t.Fatalf("decode monolith Gmail JSON: %v; body=%s", err, monolithBody)
	}
	if err := json.Unmarshal([]byte(goBody), &goValue); err != nil {
		t.Fatalf("decode Go Gmail JSON: %v; body=%s", err, goBody)
	}
	normalizeGmailJSON(monolithValue, path)
	normalizeGmailJSON(goValue, path)
	if !reflect.DeepEqual(monolithValue, goValue) {
		monolithJSON, _ := json.Marshal(monolithValue)
		goJSON, _ := json.Marshal(goValue)
		t.Fatalf("Gmail JSON differs\nmonolith: %s\nGo:       %s", monolithJSON, goJSON)
	}
}

func normalizeGmailJSON(value any, path string) {
	if response, ok := value.(map[string]any); ok {
		delete(response, "timestamp")
		if response["path"] == path {
			response["path"] = strings.Replace(path, "/api/v1/", "/api/v2/", 1)
		}
	}
}

func assertGmailAuthorizationURLParity(t *testing.T, monolithBody, goBody string) {
	t.Helper()
	var monolithResponse, goResponse struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal([]byte(monolithBody), &monolithResponse); err != nil {
		t.Fatalf("decode monolith Gmail connect response: %v", err)
	}
	if err := json.Unmarshal([]byte(goBody), &goResponse); err != nil {
		t.Fatalf("decode Go Gmail connect response: %v", err)
	}
	monolithURL, err := url.Parse(monolithResponse.Data)
	if err != nil {
		t.Fatalf("parse monolith authorization URL: %v", err)
	}
	goURL, err := url.Parse(goResponse.Data)
	if err != nil {
		t.Fatalf("parse Go authorization URL: %v", err)
	}
	monolithQuery, goQuery := monolithURL.Query(), goURL.Query()
	monolithQuery.Del("state")
	goQuery.Del("state")
	if monolithURL.Scheme != goURL.Scheme || monolithURL.Host != goURL.Host || monolithURL.Path != goURL.Path || !reflect.DeepEqual(monolithQuery, goQuery) {
		t.Fatalf("Gmail authorization URL differs: monolith=%s Go=%s", monolithURL.Redacted(), goURL.Redacted())
	}
}

func openGmailParityPool(t *testing.T, ctx context.Context, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open isolated Gmail parity database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func gmailOAuthStateCount(t *testing.T, ctx context.Context, database pg.QueryRower) int {
	t.Helper()
	var count int
	if err := database.QueryRow(ctx, `SELECT count(*) FROM gmail_oauth_states WHERE user_id=$1::uuid`, gmailParityUserID).Scan(&count); err != nil {
		t.Fatalf("count isolated Gmail OAuth states: %v", err)
	}
	return count
}
