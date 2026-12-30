package effects

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

//nolint:gocognit,gocyclo // The single flow verifies OAuth signing and the exact outbound message contract.
func TestFCMAdapterSignsOAuthAssertionAndSendsHTTPv1Message(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var tokenRequests, messageRequests int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/token":
			tokenRequests++
			if err := request.ParseForm(); err != nil {
				t.Fatal(err)
			}
			assertFCMAssertion(t, request.Form.Get("assertion"), key, server.URL+"/token")
			if request.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
				t.Errorf("grant type=%q", request.Form.Get("grant_type"))
			}
			_, _ = writer.Write([]byte(`{"access_token":"local-token","expires_in":3600}`))
		case "/messages:send":
			messageRequests++
			if request.Header.Get("Authorization") != "Bearer local-token" {
				t.Errorf("authorization header=%q", request.Header.Get("Authorization"))
			}
			var body struct {
				Message struct {
					Token        string            `json:"token"`
					Notification map[string]string `json:"notification"`
					Data         map[string]string `json:"data"`
				} `json:"message"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Message.Token != "device-token" || body.Message.Data["notificationId"] != "notice-9" || body.Message.Notification["body"] != "Budget warning" {
				t.Errorf("FCM payload=%+v", body.Message)
			}
			writer.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected FCM path %q", request.URL.Path)
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	adapter := newTestFCMAdapter(t, server.URL, key)
	message := PushMessage{NotificationID: "notice-9", Type: "BUDGET_WARNING", Title: "Budget warning", Body: "Budget warning"}
	for range 2 {
		if err := adapter.Send(context.Background(), "device-token", message); err != nil {
			t.Fatal(err)
		}
	}
	if tokenRequests != 1 || messageRequests != 2 {
		t.Fatalf("OAuth requests=%d FCM sends=%d", tokenRequests, messageRequests)
	}
}

func TestFCMAdapterMarksNotFoundDeviceUnregistered(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			_, _ = writer.Write([]byte(`{"access_token":"local-token","expires_in":3600}`))
			return
		}
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(`{"error":{"details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`))
	}))
	defer server.Close()
	adapter := newTestFCMAdapter(t, server.URL, key)
	err = adapter.Send(context.Background(), "dead-token", PushMessage{})
	if !errors.Is(err, ErrDeviceUnregistered) {
		t.Fatalf("unregistered FCM result=%v", err)
	}
}

func TestFCMAdapterRetriesOnly503AndHonorsRetryAfter(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var sends int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			_, _ = writer.Write([]byte(`{"access_token":"local-token","expires_in":3600}`))
			return
		}
		sends++
		if sends == 1 {
			writer.Header().Set("Retry-After", "2")
			writer.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	adapter := newTestFCMAdapter(t, server.URL, key)
	var delays []time.Duration
	adapter.wait = func(_ context.Context, delay time.Duration) error { delays = append(delays, delay); return nil }
	if err := adapter.Send(context.Background(), "device-token", PushMessage{}); err != nil {
		t.Fatal(err)
	}
	if sends != 2 || len(delays) != 1 || delays[0] != 2*time.Second {
		t.Fatalf("FCM sends=%d retry delays=%v", sends, delays)
	}
	response := &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header)}
	if _, retry, _ := retryDelay(response, 0); retry {
		t.Fatal("FCM 500 was retried; monolith retries only 503")
	}
}

func TestFCMAdapterReportsResponseBodyCloseFailure(t *testing.T) {
	closeErr := errors.New("close failed")
	adapter := &FCMAdapter{client: &http.Client{Transport: fcmRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       fcmCloseErrorBody{Reader: strings.NewReader(""), err: closeErr},
			Header:     make(http.Header),
		}, nil
	})}}
	if err := adapter.sendMessage(context.Background(), []byte(`{}`), "token"); !errors.Is(err, closeErr) {
		t.Fatalf("sendMessage() error = %v, want body close failure", err)
	}
}

type fcmRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip fcmRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

type fcmCloseErrorBody struct {
	io.Reader
	err error
}

func (body fcmCloseErrorBody) Close() error { return body.err }

func newTestFCMAdapter(t *testing.T, endpoint string, key *rsa.PrivateKey) *FCMAdapter {
	t.Helper()
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := json.Marshal(serviceAccount{ProjectID: "local-project", ClientEmail: "sender@example.test",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKey})), TokenURI: endpoint + "/token"})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewFCMAdapter(credentials, nil)
	if err != nil {
		t.Fatal(err)
	}
	adapter.endpoint = endpoint + "/messages:send"
	return adapter
}

func assertFCMAssertion(t *testing.T, assertion string, key *rsa.PrivateKey, audience string) {
	t.Helper()
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT parts=%d", len(parts))
	}
	encoded, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims jwtClaims
	if err := json.Unmarshal(encoded, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Issuer != "sender@example.test" || claims.Scope != firebaseMessagingScope || claims.Audience != audience || claims.Expires-claims.IssuedAt != int64(time.Hour/time.Second) {
		t.Fatalf("OAuth JWT claims=%+v", claims)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
		t.Fatalf("verify OAuth JWT signature: %v", err)
	}
}
