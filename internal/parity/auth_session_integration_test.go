//go:build integration

package parity

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/session"
)

func TestAuthenticationRoutesMatchMonolithWithoutCognitoSideEffects(t *testing.T) {
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("isolated Cognito token issuer settings are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	token, err := SignAccessToken(privateKey, issuer, "parity-owner", clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	handler := session.New(session.Config{
		ClientID: clientID, AllowedOrigins: []string{"http://localhost:5173"}, SecureCookies: true,
		RefreshTokenMaxAge: 5 * 24 * time.Hour,
	}, session.Dependencies{})

	tests := []struct {
		name, method, path, routeKey, query, body string
		headers                                   map[string]string
	}{
		{name: "session rejects missing token fields", method: http.MethodPost, path: "/api/v1/auth/session", routeKey: "POST /api/v1/auth/session", body: `{"idToken":"","refreshToken":""}`},
		{name: "restore clears cookies without a refresh token", method: http.MethodPost, path: "/api/v1/auth/session/restore", routeKey: "POST /api/v1/auth/session/restore", headers: map[string]string{"Origin": "http://localhost:5173"}},
		{name: "logout clears cookies without a refresh token", method: http.MethodPost, path: "/api/v1/auth/session/logout", routeKey: "POST /api/v1/auth/session/logout", headers: map[string]string{"Origin": "http://localhost:5173"}},
		{name: "password rejects invalid length", method: http.MethodPost, path: "/api/v1/auth/password", routeKey: "POST /api/v1/auth/password", body: `{"password":"short"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertQDEndpointParity(t, handler, test.method, test.path, test.routeKey, test.query, test.body, "parity-owner", nil, test.headers)
		})
	}
	response, err := handler.Handle(t.Context(), authorizedAuthEvent(token, clientID, http.MethodPost, "/api/v1/auth/session/logout", "", "http://localhost:5173"))
	if err != nil || response.StatusCode != http.StatusNoContent || len(response.Cookies) != 3 {
		t.Fatalf("logout cookie clearing response=%+v err=%v", response, err)
	}
}

func authorizedAuthEvent(token, clientID, method, path, body, origin string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: method + " " + path, RawPath: path, Body: body,
		Headers: map[string]string{"origin": origin, "accept-language": "en"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: method + " " + path,
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "parity-owner", "token_use": "access", "client_id": clientID, "access_token": token},
			}},
		},
	}
}
