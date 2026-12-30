package session

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

//nolint:gocyclo // One session test verifies token refresh and all version-scoped cookie attributes.
func TestEstablishRefreshesTokensAndSetsVersionScopedCookies(t *testing.T) {
	provider := &fakeSessionProvider{tokens: sessionTokens("new-access", "new-id", "rotated-refresh")}
	verifier := fakeVerifier{
		"id":         testClaims("user-1", time.Hour),
		"new-access": testClaims("user-1", time.Hour),
		"new-id":     testClaims("user-1", time.Hour),
	}
	handler := testHandler(provider, verifier, nil)
	event := authorizedSessionEvent("POST", "/api/v2/auth/session", "{\"idToken\":\"id\",\"refreshToken\":\"refresh\"}")

	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || provider.refreshCalls != 1 {
		t.Fatalf("status=%d refreshCalls=%d, want 200 and one refresh", response.StatusCode, provider.refreshCalls)
	}
	var body sessionTokensResponse
	if err := json.Unmarshal([]byte(response.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.AccessToken != "new-access" || body.IDToken != "new-id" || len(response.Cookies) != 3 {
		t.Fatalf("response body=%+v cookies=%v", body, response.Cookies)
	}
	for index, value := range response.Cookies {
		path := "Path=/api/v2/auth/session/restore"
		if index == 2 {
			path = "Path=/api/v2/auth/session"
		}
		for _, want := range []string{path, "HttpOnly", "Secure", "SameSite=Lax"} {
			if !strings.Contains(value, want) {
				t.Errorf("cookie %q missing %q", value, want)
			}
		}
	}
	if !strings.Contains(response.Cookies[2], "bflow_refresh=rotated-refresh") {
		t.Errorf("refresh cookie did not use rotated token: %q", response.Cookies[2])
	}
}

func TestEstablishRejectsMismatchedIDTokenBeforeRefresh(t *testing.T) {
	provider := &fakeSessionProvider{}
	handler := testHandler(provider, fakeVerifier{"id": testClaims("other-user", time.Hour)}, nil)
	event := authorizedSessionEvent("POST", "/api/v1/auth/session", "{\"idToken\":\"id\",\"refreshToken\":\"refresh\"}")

	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusUnauthorized || provider.refreshCalls != 0 {
		t.Fatalf("status=%d refreshCalls=%d, want 401 and no refresh", response.StatusCode, provider.refreshCalls)
	}
}

func TestRestoreReturnsStillValidCookiesWithoutRefreshing(t *testing.T) {
	provider := &fakeSessionProvider{}
	handler := testHandler(provider, fakeVerifier{
		"existing-access": testClaims("user-1", time.Hour),
		"existing-id":     testClaims("user-1", time.Hour),
	}, nil)
	event := sessionEvent("POST", "/api/v1/auth/session/restore", "https://app.example.test")
	event.Cookies = []string{"bflow_refresh=refresh", "bflow_access=existing-access", "bflow_id=existing-id"}

	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || provider.refreshCalls != 0 || len(response.Cookies) != 0 {
		t.Fatalf("status=%d refreshCalls=%d cookies=%v", response.StatusCode, provider.refreshCalls, response.Cookies)
	}
	var body sessionTokensResponse
	if err := json.Unmarshal([]byte(response.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.AccessToken != "existing-access" || body.IDToken != "existing-id" {
		t.Fatalf("restore body=%+v", body)
	}
}

func TestRestoreRefreshesExpiredTokensAndUpdatesRotatedCookies(t *testing.T) {
	provider := &fakeSessionProvider{tokens: sessionTokens("new-access", "new-id", "next-refresh")}
	handler := testHandler(provider, fakeVerifier{
		"old-access": testClaims("user-1", 10*time.Second),
		"old-id":     testClaims("user-1", time.Hour),
		"new-access": testClaims("user-1", time.Hour),
		"new-id":     testClaims("user-1", time.Hour),
	}, nil)
	event := sessionEvent("POST", "/api/v2/auth/session/restore", "https://app.example.test")
	event.Cookies = []string{"bflow_refresh=refresh", "bflow_access=old-access", "bflow_id=old-id"}

	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || provider.refreshCalls != 1 || len(response.Cookies) != 3 {
		t.Fatalf("status=%d refreshCalls=%d cookies=%v", response.StatusCode, provider.refreshCalls, response.Cookies)
	}
	if !strings.Contains(response.Cookies[2], "bflow_refresh=next-refresh") || !strings.Contains(response.Cookies[0], "Path=/api/v2/auth/session/restore") {
		t.Fatalf("rotated session cookies=%v", response.Cookies)
	}
}

func TestRestoreWithoutRefreshCookieClearsAllCookies(t *testing.T) {
	handler := testHandler(&fakeSessionProvider{}, fakeVerifier{}, nil)
	response, err := handler.Handle(context.Background(), sessionEvent("POST", "/api/v1/auth/session/restore", "https://app.example.test"))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusUnauthorized || len(response.Cookies) != 3 {
		t.Fatalf("status=%d cookies=%v, want 401 and three clears", response.StatusCode, response.Cookies)
	}
	for _, value := range response.Cookies {
		if !strings.Contains(value, "Max-Age=0") || !strings.Contains(value, "HttpOnly") {
			t.Errorf("cookie was not securely cleared: %q", value)
		}
	}
}

func TestSessionRequiresTrustedOriginOnlyForBrowserOperations(t *testing.T) {
	handler := testHandler(&fakeSessionProvider{}, fakeVerifier{}, nil)
	for _, path := range []string{"/api/v1/auth/session/restore", "/api/v1/auth/session/logout"} {
		response, err := handler.Handle(context.Background(), sessionEvent("POST", path, "https://evil.example"))
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("%s status=%d, want 403", path, response.StatusCode)
		}
	}
}

func TestLogoutClearsCookiesEvenWhenCognitoRevokeFails(t *testing.T) {
	provider := &fakeSessionProvider{revokeErr: errors.New("network unavailable")}
	handler := testHandler(provider, fakeVerifier{}, nil)
	event := sessionEvent("POST", "/api/v2/auth/session/logout", "https://app.example.test")
	event.Cookies = []string{"bflow_refresh=refresh"}

	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNoContent || len(response.Cookies) != 3 || provider.revokeCalls != 1 {
		t.Fatalf("status=%d cookies=%v revokeCalls=%d", response.StatusCode, response.Cookies, provider.revokeCalls)
	}
}

func TestPasswordValidatesAndUsesAuthenticatedSubject(t *testing.T) {
	setter := &fakePasswordSetter{}
	handler := testHandler(&fakeSessionProvider{}, fakeVerifier{}, setter)
	event := authorizedSessionEvent("POST", "/api/v2/auth/password", "{\"password\":\"12345678\"}")
	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || setter.subject != "user-1" || setter.password != "12345678" {
		t.Fatalf("status=%d subject=%q password=%q", response.StatusCode, setter.subject, setter.password)
	}
	bad := authorizedSessionEvent("POST", "/api/v1/auth/password", "{\"password\":\"short\"}")
	response, err = handler.Handle(context.Background(), bad)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid password status=%d, want 400", response.StatusCode)
	}
	var failure struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
		Path    string `json:"path"`
	}
	if err := json.Unmarshal([]byte(response.Body), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.Success || failure.Code != "VALIDATION_ERROR" || failure.Path != "/api/v1/auth/password" {
		t.Fatalf("validation response=%+v", failure)
	}
}

func TestPasswordRejectsNonFederatedUsers(t *testing.T) {
	setter := &fakePasswordSetter{err: effects.ErrLocalPasswordNotAllowed}
	handler := testHandler(&fakeSessionProvider{}, fakeVerifier{}, setter)
	event := authorizedSessionEvent("POST", "/api/v1/auth/password", "{\"password\":\"12345678\"}")
	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d, want 403", response.StatusCode)
	}
}

type fakeVerifier map[string]authn.Claims

func (verifier fakeVerifier) Verify(_ context.Context, token, _ string) (authn.Claims, error) {
	claims, ok := verifier[token]
	if !ok {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

type fakeSessionProvider struct {
	tokens       effects.SessionTokens
	refreshErr   error
	revokeErr    error
	refreshCalls int
	revokeCalls  int
}

func (provider *fakeSessionProvider) RefreshSession(context.Context, string, string) (effects.SessionTokens, error) {
	provider.refreshCalls++
	return provider.tokens, provider.refreshErr
}

func (provider *fakeSessionProvider) RevokeSession(context.Context, string, string) error {
	provider.revokeCalls++
	return provider.revokeErr
}

type fakePasswordSetter struct {
	subject  string
	password string
	err      error
}

func (setter *fakePasswordSetter) SetPermanentPassword(_ context.Context, subject, password string) error {
	setter.subject, setter.password = subject, password
	return setter.err
}

func testHandler(provider effects.CognitoSession, verifier tokenVerifier, setter passwordSetter) *Handler {
	return New(Config{ClientID: "web-client", AllowedOrigins: []string{"https://app.example.test"}, SecureCookies: true},
		Dependencies{Cognito: provider, Verifier: verifier, Password: setter})
}

func sessionTokens(access, id, refresh string) effects.SessionTokens {
	return effects.SessionTokens{AccessToken: access, IDToken: id, RefreshToken: refresh, ExpiresIn: 900, HasExpiry: true}
}

func testClaims(subject string, expiry time.Duration) authn.Claims {
	return authn.Claims{"sub": subject, "exp": float64(time.Now().Add(expiry).Unix())}
}

func sessionEvent(method, path, origin string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath: path,
		Headers: map[string]string{"origin": origin},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path},
		},
	}
}

func authorizedSessionEvent(method, path, body string) events.APIGatewayV2HTTPRequest {
	event := sessionEvent(method, path, "")
	event.Body = body
	event.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
		JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
			Claims: map[string]string{"sub": "user-1", "token_use": "access"},
		},
	}
	return event
}
