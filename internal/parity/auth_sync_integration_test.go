//go:build integration

package parity

import (
	"context"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	"github.com/diazzzdev/bflow-serverless/internal/users"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthSyncMatchesMonolith(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDatabaseURL := os.Getenv("PARITY_DATABASE_URL")
	goDatabaseURL := os.Getenv("PARITY_WRITE_DATABASE_URL")
	issuer := os.Getenv("PARITY_ISSUER_URI")
	clientID := os.Getenv("PARITY_CLIENT_ID")
	keyPath := os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if monolithURL == "" || monolithDatabaseURL == "" || goDatabaseURL == "" {
		t.Skip("set isolated monolith and Go parity database URLs")
	}
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("PARITY_ISSUER_URI, PARITY_CLIENT_ID, and PARITY_PRIVATE_KEY_PATH are required")
	}

	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	const subject = "parity-owner"
	const email = "parity-owner@example.test"
	const name = "Parity Owner"
	now := time.Now()
	accessToken, err := SignAccessToken(privateKey, issuer, subject, clientID, now)
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	idToken, err := SignIDToken(privateKey, IDTokenAttributes{
		Issuer: issuer, Subject: subject, ClientID: clientID, Email: email, Name: name, EmailVerified: true,
	}, now)
	if err != nil {
		t.Fatalf("sign synthetic ID token: %v", err)
	}
	requestBody, err := json.Marshal(map[string]string{"idToken": idToken})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, goDatabaseURL)
	if err != nil {
		t.Fatalf("open Go parity database: %v", err)
	}
	defer pool.Close()
	verifier := authn.NewVerifierWithIssuer(issuer, []string{clientID})
	handler := users.NewHandler(users.NewService(users.NewPostgresRepository(pool), verifier), nil)
	event := events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: "POST /api/v1/auth/sync", RawPath: "/api/v1/auth/sync",
		Headers: map[string]string{"content-type": "application/json", "accept-language": "en"},
		Body:    string(requestBody),
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "POST /api/v1/auth/sync",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodPost, Path: "/api/v1/auth/sync"},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": subject, "token_use": "access", "client_id": clientID,
					"email": email, "email_verified": "true", "name": name},
			}},
		},
	}
	goResponse, err := handler.Handle(ctx, event)
	if err != nil {
		t.Fatalf("call Go auth sync handler: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, monolithURL+"/api/v1/auth/sync", strings.NewReader(string(requestBody)))
	if err != nil {
		t.Fatalf("create monolith auth sync request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "en")
	monolithResponse, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("call monolith auth sync: %v", err)
	}
	defer monolithResponse.Body.Close()
	monolithBody, err := io.ReadAll(monolithResponse.Body)
	if err != nil {
		t.Fatalf("read monolith auth sync response: %v", err)
	}
	if goResponse.StatusCode != monolithResponse.StatusCode {
		t.Fatalf("HTTP status differs: monolith=%d Go=%d; monolith=%s Go=%s", monolithResponse.StatusCode, goResponse.StatusCode, monolithBody, goResponse.Body)
	}

	var monolithJSON, goJSON map[string]any
	if err := json.Unmarshal(monolithBody, &monolithJSON); err != nil {
		t.Fatalf("decode monolith auth sync response: %v", err)
	}
	if err := json.Unmarshal([]byte(goResponse.Body), &goJSON); err != nil {
		t.Fatalf("decode Go auth sync response: %v", err)
	}
	normalizeAuthSyncResponse(monolithJSON)
	normalizeAuthSyncResponse(goJSON)
	if !reflect.DeepEqual(monolithJSON, goJSON) {
		monolithBody, _ = json.Marshal(monolithJSON)
		goBody, _ := json.Marshal(goJSON)
		t.Fatalf("JSON differs\nmonolith: %s\nGo:       %s", monolithBody, goBody)
	}
}

func normalizeAuthSyncResponse(response map[string]any) {
	delete(response, "timestamp")
	data := response
	if wrapped, ok := response["data"].(map[string]any); ok {
		data = wrapped
	}
	if subscription, ok := data["subscription"].(map[string]any); ok {
		delete(subscription, "id")
		for _, key := range []string{"startsAt", "endsAt", "nextBillingAt", "trialEndsAt", "currentPeriodEnd"} {
			delete(subscription, key)
		}
	}
	if wallets, ok := data["wallets"].([]any); ok {
		for _, value := range wallets {
			if wallet, ok := value.(map[string]any); ok {
				delete(wallet, "createdAt")
				delete(wallet, "updatedAt")
			}
		}
	}
}
