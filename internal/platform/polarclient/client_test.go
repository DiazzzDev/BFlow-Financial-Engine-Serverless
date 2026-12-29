package polarclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestCreateCheckoutUsesPolarContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertPolarCheckoutRequest(t, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"checkout-id","url":"https://polar.test/checkout"}`))
	}))
	defer server.Close()
	client := New("sandbox", "test-token", server.Client())
	client.baseURL = server.URL
	checkout, err := client.CreateCheckout(context.Background(), CheckoutRequest{ProductID: "prod", CustomerEmail: "user@example.test", ExternalCustomerID: "user-id", SuccessURL: "https://app.test/billing/success?checkout_id={CHECKOUT_ID}", ReturnURL: "https://app.test/pricing"})
	if err != nil {
		t.Fatal(err)
	}
	if checkout.ID != "checkout-id" || checkout.URL != "https://polar.test/checkout" {
		t.Fatalf("checkout=%+v", checkout)
	}
}

func assertPolarCheckoutRequest(t *testing.T, request *http.Request) {
	t.Helper()
	if request.Method != http.MethodPost || request.URL.Path != "/v1/checkouts" {
		t.Fatalf("request=%s %s", request.Method, request.URL.Path)
	}
	if request.Header.Get("Authorization") != "Bearer test-token" {
		t.Fatalf("Authorization=%q", request.Header.Get("Authorization"))
	}
	var body map[string]any
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["customer_email"] != "user@example.test" || body["external_customer_id"] != "user-id" {
		t.Fatalf("checkout payload=%v", body)
	}
	metadata := body["metadata"].(map[string]any)
	if metadata["userId"] != "user-id" {
		t.Fatalf("metadata=%v", metadata)
	}
	if body["allow_trial"] != true || body["trial_interval_count"] != float64(7) {
		t.Fatalf("trial contract=%v", body)
	}
}

func TestRejectsUnconfiguredPolarToken(t *testing.T) {
	client := New("sandbox", "", nil)
	if _, err := client.CreatePortal(context.Background(), "customer"); err == nil {
		t.Fatal("CreatePortal succeeded without token")
	}
}
