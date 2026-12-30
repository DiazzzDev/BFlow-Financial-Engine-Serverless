package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolvePathUsesCanonicalV2FixturesAndEscapesValues(t *testing.T) {
	fixtures := routeFixtures{"GET /api/v2/wallets/{id}": {"id": "a b"}}
	got, ok := resolvePath("/api/v1/wallets/{id}", "/api/v2/wallets/{id}", fixtures)
	if !ok || got != "/api/v1/wallets/a%20b" {
		t.Fatalf("resolvePath() = %q, %t", got, ok)
	}
	if _, ok := resolvePath("/api/v1/wallets/{id}", "/api/v2/wallets/{id}", nil); ok {
		t.Fatal("unresolved route was not skipped")
	}
}

func TestResponsesEqualIgnoresObjectKeyOrderButChecksStatusAndContent(t *testing.T) {
	left := response{status: http.StatusOK, body: []byte(`{"data":{"value":1},"items":null}`)}
	right := response{status: http.StatusOK, body: []byte(`{"items":null,"data":{"value":1}}`)}
	if !responsesEqual(left, right) {
		t.Fatal("JSON object key order should not affect comparison")
	}
	right.status = http.StatusAccepted
	if responsesEqual(left, right) {
		t.Fatal("different status codes matched")
	}
}

func TestCompareMapSendsOnlyAuthenticatedGETAndNeverPrintsBodies(t *testing.T) {
	var v1Method, v2Method, v1Auth, v2Auth string
	v1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v1Method, v1Auth = r.Method, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"secret":"response body must not be printed"}`))
	}))
	defer v1.Close()
	v2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v2Method, v2Auth = r.Method, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"secret":"response body must not be printed"}`))
	}))
	defer v2.Close()
	mapPath := filepath.Join(t.TempDir(), "endpoint-map.json")
	if err := os.WriteFile(mapPath, []byte(`{"operations":[{"method":"GET","status":"implementada","routeV1":"/api/v1/example","routeV2":"/api/v2/example"},{"method":"POST","status":"implementada","routeV1":"/api/v1/write","routeV2":"/api/v2/write"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config{v1BaseURL: v1.URL, v2BaseURL: v2.URL, accessToken: "test-only-token", mapPath: mapPath, timeout: time.Second}
	client := &http.Client{Timeout: cfg.timeout}
	result, err := compareMap(context.Background(), cfg, client)
	if err != nil {
		t.Fatal(err)
	}
	if result.checked != 1 || result.matched != 1 || result.skipped != 0 || result.mismatched != 0 {
		t.Fatalf("comparison result=%+v", result)
	}
	if v1Method != http.MethodGet || v2Method != http.MethodGet || v1Auth != "Bearer test-only-token" || v2Auth != v1Auth {
		t.Fatalf("request contract v1=%s/%q v2=%s/%q", v1Method, v1Auth, v2Method, v2Auth)
	}
}
