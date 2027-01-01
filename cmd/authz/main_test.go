package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

const (
	authorizerTestClientID = "test-client"
	authorizerTestOrigin   = "https://app.example.test"
)

func TestAuthorizeAcceptsBearerAndReturnsGatewayContext(t *testing.T) {
	key, issuer := setupAuthorizerTest(t)
	token := signAuthorizerToken(t, key, accessClaims(issuer, "user-1"))

	response, err := authorize(context.Background(), events.APIGatewayV2CustomAuthorizerV2Request{
		Headers: map[string]string{"authorization": "Bearer " + token},
	})
	if err != nil || !response.IsAuthorized {
		t.Fatalf("authorize() = (%+v, %v), want authorized", response, err)
	}
	if response.Context["sub"] != "user-1" || response.Context["email"] != "access@example.test" ||
		response.Context["name"] != "Access Name" || response.Context["token_use"] != "access" ||
		response.Context["email_verified"] != "false" {
		t.Fatalf("authorizer context = %#v", response.Context)
	}
}

func TestAuthorizeAcceptsTrustedCookieSessionAndPrefersIDClaims(t *testing.T) {
	key, issuer := setupAuthorizerTest(t)
	access := signAuthorizerToken(t, key, accessClaims(issuer, "user-1"))
	id := signAuthorizerToken(t, key, map[string]any{
		"iss": issuer, "token_use": "id", "aud": authorizerTestClientID, "sub": "user-1",
		"exp": time.Now().Add(time.Minute).Unix(), "email": "id@example.test", "name": "ID Name",
		"picture": "https://example.test/picture.png", "email_verified": true,
	})
	response, err := authorize(context.Background(), events.APIGatewayV2CustomAuthorizerV2Request{
		Cookies: []string{"bflow_access=" + access + "; bflow_id=" + id},
		Headers: map[string]string{"origin": authorizerTestOrigin},
	})
	if err != nil || !response.IsAuthorized {
		t.Fatalf("authorize() = (%+v, %v), want authorized", response, err)
	}
	if response.Context["sub"] != "user-1" || response.Context["email"] != "id@example.test" ||
		response.Context["name"] != "ID Name" || response.Context["picture"] != "https://example.test/picture.png" ||
		response.Context["email_verified"] != "true" {
		t.Fatalf("authorizer context = %#v", response.Context)
	}
}

func TestAuthorizeRejectsInvalidCookieOriginAndMismatchedIdentity(t *testing.T) {
	key, issuer := setupAuthorizerTest(t)
	access := signAuthorizerToken(t, key, accessClaims(issuer, "user-1"))
	otherID := signAuthorizerToken(t, key, map[string]any{
		"iss": issuer, "token_use": "id", "aud": authorizerTestClientID, "sub": "user-2",
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	tests := []struct {
		name    string
		request events.APIGatewayV2CustomAuthorizerV2Request
	}{
		{
			name: "cookie request from an untrusted origin",
			request: events.APIGatewayV2CustomAuthorizerV2Request{
				Cookies: []string{"bflow_access=" + access},
				Headers: map[string]string{"origin": "https://attacker.example.test"},
			},
		},
		{
			name: "access and ID token subjects differ",
			request: events.APIGatewayV2CustomAuthorizerV2Request{
				Cookies: []string{"bflow_access=" + access + "; bflow_id=" + otherID},
				Headers: map[string]string{"origin": authorizerTestOrigin},
			},
		},
		{name: "missing credentials", request: events.APIGatewayV2CustomAuthorizerV2Request{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := authorize(context.Background(), test.request)
			if err != nil || response.IsAuthorized || len(response.Context) != 0 {
				t.Fatalf("authorize() = (%+v, %v), want a clean denial", response, err)
			}
		})
	}
}

func setupAuthorizerTest(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := authorizerJWKS(t, &key.PublicKey)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(jwks)
	}))
	verify = authn.NewVerifierWithIssuer(server.URL, []string{authorizerTestClientID})
	allowedOrigins = map[string]bool{authorizerTestOrigin: true}
	t.Cleanup(func() {
		verify = nil
		allowedOrigins = nil
		server.Close()
	})
	return key, server.URL
}

func accessClaims(issuer, subject string) map[string]any {
	return map[string]any{
		"iss": issuer, "token_use": "access", "client_id": authorizerTestClientID,
		"sub": subject, "exp": time.Now().Add(time.Minute).Unix(),
		"email": "access@example.test", "name": "Access Name", "email_verified": false,
	}
}

func signAuthorizerToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	encode := func(value any) string {
		payload, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(payload)
	}
	message := encode(map[string]string{"alg": "RS256", "kid": "test-key"}) + "." + encode(claims)
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return message + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func authorizerJWKS(t *testing.T, key *rsa.PublicKey) []byte {
	t.Helper()
	exponent := big.NewInt(int64(key.E))
	body, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS256",
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(exponent.Bytes()),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return body
}
