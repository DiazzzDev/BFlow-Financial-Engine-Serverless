package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	paritylib "github.com/diazzzdev/bflow-serverless/internal/parity"
	"github.com/jackc/pgx/v5/pgxpool"
)

type writeParityConfig struct {
	monolithURL  string
	monolithDB   string
	goDB         string
	writeAdminDB string
	issuer       string
	clientID     string
	privateKey   string
	sesStubURL   string
}

func writeParityConfigFromEnv(t *testing.T) (writeParityConfig, bool) {
	t.Helper()
	config := writeParityConfig{
		monolithURL:  strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/"),
		monolithDB:   os.Getenv("PARITY_DATABASE_URL"),
		goDB:         os.Getenv("PARITY_WRITE_DATABASE_URL"),
		writeAdminDB: os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL"),
		issuer:       os.Getenv("PARITY_ISSUER_URI"),
		clientID:     os.Getenv("PARITY_CLIENT_ID"),
		privateKey:   os.Getenv("PARITY_PRIVATE_KEY_PATH"),
		sesStubURL:   strings.TrimRight(os.Getenv("PARITY_SES_STUB_URL"), "/"),
	}
	if config.monolithURL == "" || config.monolithDB == "" || config.goDB == "" {
		return writeParityConfig{}, false
	}
	if config.issuer == "" || config.clientID == "" || config.privateKey == "" {
		t.Fatal("parity token issuer, client ID, and private key path are required")
	}
	return config, true
}

func openWriteParityPool(t *testing.T, ctx context.Context, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func openWriteParityAdminPool(t *testing.T, ctx context.Context, config writeParityConfig) *pgxpool.Pool {
	t.Helper()
	if config.writeAdminDB == "" {
		t.Fatal("isolated admin database URL is required for fixture and audit inspection")
	}
	return openWriteParityPool(t, ctx, config.writeAdminDB)
}

func accessToken(t *testing.T, config writeParityConfig, now time.Time) string {
	return accessTokenFor(t, config, "parity-owner", now)
}

func accessTokenFor(t *testing.T, config writeParityConfig, subject string, now time.Time) string {
	t.Helper()
	key, err := os.ReadFile(config.privateKey)
	if err != nil {
		t.Fatal(err)
	}
	token, err := paritylib.SignAccessToken(key, config.issuer, subject, config.clientID, now)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func requestMonolith(baseURL, token, method, path string, body []byte) (httpWriteResponse, error) {
	request, err := http.NewRequest(method, baseURL+path, bytes.NewReader(body))
	if err != nil {
		return httpWriteResponse{}, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "es")
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	if err != nil {
		return httpWriteResponse{}, err
	}
	responseBody, err := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	return httpWriteResponse{status: response.StatusCode, body: responseBody, headers: response.Header.Clone()}, errors.Join(err, closeErr)
}

type httpWriteResponse struct {
	status  int
	body    []byte
	headers http.Header
}

func postMonolith(baseURL, token, path string, body []byte) (httpWriteResponse, error) {
	return postMonolithWithHeaders(baseURL, token, path, body, nil)
}

func postMonolithWithHeaders(baseURL, token, path string, body []byte, headers map[string]string) (httpWriteResponse, error) {
	request, err := http.NewRequest(http.MethodPost, baseURL+path, bytes.NewReader(body))
	if err != nil {
		return httpWriteResponse{}, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "es")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	if err != nil {
		return httpWriteResponse{}, err
	}
	responseBody, err := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	return httpWriteResponse{status: response.StatusCode, body: responseBody, headers: response.Header.Clone()}, errors.Join(err, closeErr)
}

func assertSameWriteResponse(t *testing.T, monoStatus int, monoBody []byte, goStatus int, goBody []byte) {
	t.Helper()
	if monoStatus != goStatus {
		t.Fatalf("HTTP status differs: monolith=%d Go=%d", monoStatus, goStatus)
	}
	var mono, goValue map[string]any
	if err := json.Unmarshal(monoBody, &mono); err != nil {
		t.Fatalf("decode monolith response %s: %v", monoBody, err)
	}
	if err := json.Unmarshal(goBody, &goValue); err != nil {
		t.Fatalf("decode Go response %s: %v", goBody, err)
	}
	delete(mono, "timestamp")
	delete(goValue, "timestamp")
	if monoData, ok := mono["data"].(map[string]any); ok {
		delete(monoData, "id")
	}
	if goData, ok := goValue["data"].(map[string]any); ok {
		delete(goData, "id")
	}
	if !reflect.DeepEqual(mono, goValue) {
		t.Fatalf("response envelopes differ:\nmonolith=%s\nGo=%s", monoBody, goBody)
	}
}
