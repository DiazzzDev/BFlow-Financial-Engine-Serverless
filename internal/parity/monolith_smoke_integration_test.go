//go:build integration

package parity

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestLocalMonolithAcceptsSyntheticAccessToken(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	if baseURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("MONOLITH_BASE_URL is required when REQUIRE_INTEGRATION=1")
		}
		t.Skip("set MONOLITH_BASE_URL to run the isolated monolith smoke test")
	}

	issuer := os.Getenv("PARITY_ISSUER_URI")
	clientID := os.Getenv("PARITY_CLIENT_ID")
	keyPath := os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("PARITY_ISSUER_URI, PARITY_CLIENT_ID, and PARITY_PRIVATE_KEY_PATH are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	jwksRequest, err := http.NewRequest(http.MethodGet, issuer+"/.well-known/jwks.json", nil)
	if err != nil {
		t.Fatalf("create local JWKS request: %v", err)
	}
	jwksResponse, err := client.Do(jwksRequest)
	if err != nil {
		t.Fatalf("fetch local JWKS: %v", err)
	}
	defer jwksResponse.Body.Close()
	if jwksResponse.StatusCode != http.StatusOK {
		t.Fatalf("local JWKS returned HTTP %d, want 200", jwksResponse.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			KeyID string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(jwksResponse.Body).Decode(&jwks); err != nil {
		t.Fatalf("decode local JWKS: %v", err)
	}
	if len(jwks.Keys) != 1 || jwks.Keys[0].KeyID != parityKeyID {
		t.Fatalf("local JWKS key IDs do not match test signer")
	}
	token, err := SignAccessToken(privateKey, issuer, "parity-owner", clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}

	request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/categories", nil)
	if err != nil {
		t.Fatalf("create monolith request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("call isolated monolith: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		var failure struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(response.Body).Decode(&failure)
		t.Fatalf("GET /api/v1/categories returned HTTP %d, want 200 (code=%q message=%q)", response.StatusCode, failure.Code, failure.Message)
	}

	var envelope struct {
		Success bool              `json:"success"`
		Data    []json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode monolith response: %v", err)
	}
	if !envelope.Success || len(envelope.Data) == 0 {
		t.Fatalf("categories response success=%v data_count=%d, want success with categories", envelope.Success, len(envelope.Data))
	}

	get := func(path string) (*http.Response, error) {
		request, err := http.NewRequest(http.MethodGet, baseURL+path, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
		return client.Do(request)
	}

	walletsResponse, err := get("/api/v1/wallets?page=0&size=1")
	if err != nil {
		t.Fatalf("call paginated wallets endpoint: %v", err)
	}
	var wallets struct {
		Success bool `json:"success"`
		Data    struct {
			Content       []json.RawMessage `json:"content"`
			TotalElements int               `json:"totalElements"`
		} `json:"data"`
	}
	if err := json.NewDecoder(walletsResponse.Body).Decode(&wallets); err != nil {
		walletsResponse.Body.Close()
		t.Fatalf("decode paginated wallets response: %v", err)
	}
	walletsResponse.Body.Close()
	if walletsResponse.StatusCode != http.StatusOK || !wallets.Success ||
		wallets.Data.TotalElements != 1 || len(wallets.Data.Content) != 1 {
		t.Fatalf("GET /api/v1/wallets?page=0&size=1 returned HTTP %d, success=%v total=%d content=%d; want 200 with one wallet",
			walletsResponse.StatusCode, wallets.Success, wallets.Data.TotalElements, len(wallets.Data.Content))
	}

	budgetsResponse, err := get("/api/v1/budgets?query=Parity&page=0&size=1")
	if err != nil {
		t.Fatalf("call filtered budgets endpoint: %v", err)
	}
	var budgets struct {
		Success bool `json:"success"`
		Data    struct {
			Content       []json.RawMessage `json:"content"`
			TotalElements int               `json:"totalElements"`
		} `json:"data"`
	}
	if err := json.NewDecoder(budgetsResponse.Body).Decode(&budgets); err != nil {
		budgetsResponse.Body.Close()
		t.Fatalf("decode filtered budgets response: %v", err)
	}
	budgetsResponse.Body.Close()
	if budgetsResponse.StatusCode != http.StatusOK || !budgets.Success ||
		budgets.Data.TotalElements != 2 || len(budgets.Data.Content) != 1 {
		t.Fatalf("GET /api/v1/budgets?query=Parity&page=0&size=1 returned HTTP %d, success=%v total=%d content=%d; want 200, two matches, one result on page",
			budgetsResponse.StatusCode, budgets.Success, budgets.Data.TotalElements, len(budgets.Data.Content))
	}

	transactionsResponse, err := get("/api/v1/transactions?type=INCOME&page=0&size=1")
	if err != nil {
		t.Fatalf("call filtered transaction history endpoint: %v", err)
	}
	var transactions struct {
		Success bool `json:"success"`
		Data    struct {
			Content       []json.RawMessage `json:"content"`
			TotalElements int               `json:"totalElements"`
		} `json:"data"`
	}
	if err := json.NewDecoder(transactionsResponse.Body).Decode(&transactions); err != nil {
		transactionsResponse.Body.Close()
		t.Fatalf("decode filtered transaction history response: %v", err)
	}
	transactionsResponse.Body.Close()
	if transactionsResponse.StatusCode != http.StatusOK || !transactions.Success ||
		transactions.Data.TotalElements != 1 || len(transactions.Data.Content) != 1 {
		t.Fatalf("GET /api/v1/transactions?type=INCOME&page=0&size=1 returned HTTP %d, success=%v total=%d content=%d; want 200 with one income",
			transactionsResponse.StatusCode, transactions.Success, transactions.Data.TotalElements, len(transactions.Data.Content))
	}
}
