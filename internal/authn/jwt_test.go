package authn

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestVerifierValidatesCognitoStyleJWT(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(jwksJSON(&privateKey.PublicKey, "test-key")))
	}))
	defer server.Close()

	verifier := NewVerifier("us-east-1", "pool", []string{"web-client"})
	verifier.issuer = server.URL
	verifier.http = server.Client()
	token := signToken(t, privateKey, map[string]any{
		"iss": server.URL, "token_use": "id", "aud": "web-client",
		"sub": "user-sub", "exp": time.Now().Add(time.Minute).Unix(),
	})
	claims, err := verifier.Verify(context.Background(), token, "id")
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims["sub"] != "user-sub" {
		t.Fatalf("sub = %v, want user-sub", claims["sub"])
	}
}

func TestVerifierRejectsInvalidClaimsAndSignature(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(jwksJSON(&privateKey.PublicKey, "test-key")))
	}))
	defer server.Close()
	verifier := NewVerifier("us-east-1", "pool", []string{"web-client"})
	verifier.issuer, verifier.http = server.URL, server.Client()

	valid := map[string]any{"iss": server.URL, "token_use": "access", "client_id": "web-client", "sub": "u", "exp": time.Now().Add(time.Minute).Unix()}
	for name, claims := range map[string]map[string]any{
		"expired":  {"iss": server.URL, "token_use": "access", "client_id": "web-client", "sub": "u", "exp": time.Now().Add(-time.Minute).Unix()},
		"audience": {"iss": server.URL, "token_use": "access", "client_id": "other", "sub": "u", "exp": time.Now().Add(time.Minute).Unix()},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := verifier.Verify(context.Background(), signToken(t, privateKey, claims), "access"); err == nil {
				t.Fatal("Verify() accepted invalid claims")
			}
		})
	}
	parts := strings.Split(signToken(t, privateKey, valid), ".")
	parts[2] = base64.RawURLEncoding.EncodeToString([]byte("bad signature"))
	if _, err := verifier.Verify(context.Background(), strings.Join(parts, "."), "access"); err == nil {
		t.Fatal("Verify() accepted an invalid signature")
	}
}

func TestVerifierReportsJWKSBodyCloseFailure(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("body close failed")
	verifier := NewVerifier("us-east-1", "pool", []string{"web-client"})
	verifier.http = &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       closeFailureBody{Reader: strings.NewReader(jwksJSON(&privateKey.PublicKey, "test-key")), err: closeErr},
		}, nil
	})}
	key, err := verifier.key(context.Background(), "test-key")
	if key != nil || !errors.Is(err, closeErr) {
		t.Fatalf("key() = (%v, %v), want nil key and close error", key, err)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (roundTripper roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTripper(request)
}

type closeFailureBody struct {
	io.Reader
	err error
}

func (body closeFailureBody) Close() error { return body.err }

func signToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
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

func jwksJSON(key *rsa.PublicKey, kid string) string {
	encode := func(value *big.Int) string { return base64.RawURLEncoding.EncodeToString(value.Bytes()) }
	e := big.NewInt(int64(key.E))
	return `{"keys":[{"kty":"RSA","kid":"` + kid + `","use":"sig","alg":"RS256","n":"` + encode(key.N) + `","e":"` + encode(e) + `"}]}`
}
