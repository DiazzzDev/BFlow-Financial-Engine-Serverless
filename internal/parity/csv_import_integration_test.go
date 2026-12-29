//go:build integration

package parity

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

const csvParityWalletID = "00000000-0000-4000-8000-000000000209"

func TestCSVImportMatchesMonolith(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDatabaseURL, goDatabaseURL := os.Getenv("PARITY_DATABASE_URL"), os.Getenv("PARITY_WRITE_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if monolithURL == "" || monolithDatabaseURL == "" || goDatabaseURL == "" {
		t.Fatal("isolated monolith and both parity database URLs are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	ctx := context.Background()
	goPool, err := pgxpool.New(ctx, goDatabaseURL)
	if err != nil {
		t.Fatalf("open Go parity database: %v", err)
	}
	defer goPool.Close()
	monolithPool, err := pgxpool.New(ctx, monolithDatabaseURL)
	if err != nil {
		t.Fatalf("open monolith parity database: %v", err)
	}
	defer monolithPool.Close()

	repository := transactions.NewWriteRepository(goPool, goPool)
	writes := transactions.NewWriteService(repository)
	importer := transactions.NewCSVImportService(transactions.NewCSVImportRepository(goPool), transactions.NewCSVImportBatchExecutor(goPool, writes))
	handler := transactions.NewWriteHandlerWithCSVImport(transactions.WriteHandlerConfig{
		Service: writes, Middleware: idempotency.Middleware{Pool: goPool}, Kind: "expense", CSVImport: importer,
	})
	csvContent := strings.Join([]string{
		"type,title,description,amount,date,category",
		"EXPENSE,Imported lunch,,12.3450,2025-12-28,Parity Food",
		"INCOME,Imported bonus,CSV test income,52.10,2025-12-28,Parity Salary",
		"TRANSFER,Unsupported transfer,,9.00,2025-12-28,Parity Food",
	}, "\r\n") + "\r\n"
	body, contentType := multipartCSV(t, csvContent)
	token, err := SignAccessToken(privateKey, issuer, "parity-csv-owner", clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	goResponse, err := handler.Handle(ctx, events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: "POST /api/v1/import/csv", RawPath: "/api/v1/import/csv",
		Headers: map[string]string{"content-type": contentType, "accept-language": "en"},
		Body:    base64.StdEncoding.EncodeToString(body), IsBase64Encoded: true,
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: "POST /api/v1/import/csv",
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodPost, Path: "/api/v1/import/csv"},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "parity-csv-owner", "token_use": "access", "client_id": clientID},
			}}},
	})
	if err != nil {
		t.Fatalf("call Go CSV import: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, monolithURL+"/api/v1/import/csv?walletId="+csvParityWalletID, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create monolith CSV import request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept-Language", "en")
	monolithResponse, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("call monolith CSV import: %v", err)
	}
	defer monolithResponse.Body.Close()
	monolithBody, err := io.ReadAll(monolithResponse.Body)
	if err != nil {
		t.Fatalf("read monolith CSV import response: %v", err)
	}
	if goResponse.StatusCode != monolithResponse.StatusCode || goResponse.StatusCode != http.StatusOK {
		t.Fatalf("HTTP status differs or is not 200: monolith=%d Go=%d monolith_body=%s Go_body=%s", monolithResponse.StatusCode, goResponse.StatusCode, monolithBody, goResponse.Body)
	}

	var monolithJSON, goJSON map[string]any
	if err := json.Unmarshal(monolithBody, &monolithJSON); err != nil {
		t.Fatalf("decode monolith CSV response: %v", err)
	}
	if err := json.Unmarshal([]byte(goResponse.Body), &goJSON); err != nil {
		t.Fatalf("decode Go CSV response: %v", err)
	}
	monolithIDs := normalizeCSVResponse(t, monolithJSON)
	goIDs := normalizeCSVResponse(t, goJSON)
	if !reflect.DeepEqual(monolithJSON, goJSON) {
		monolithBody, _ = json.Marshal(monolithJSON)
		goBody, _ := json.Marshal(goJSON)
		t.Fatalf("JSON differs\nmonolith: %s\nGo:       %s", monolithBody, goBody)
	}
	if len(monolithIDs) != 2 || len(goIDs) != 2 {
		t.Fatalf("successful transaction IDs differ: monolith=%v Go=%v", monolithIDs, goIDs)
	}
	monolithRows := persistedCSVTransactions(t, monolithPool, monolithIDs)
	goRows := persistedCSVTransactions(t, goPool, goIDs)
	if !reflect.DeepEqual(monolithRows, goRows) {
		t.Fatalf("persisted transaction rows differ: monolith=%+v Go=%+v", monolithRows, goRows)
	}
	monolithBalance, monolithVersion := csvWalletState(t, monolithPool)
	goBalance, goVersion := csvWalletState(t, goPool)
	if monolithBalance != goBalance || monolithVersion != goVersion {
		t.Fatalf("wallet balance/version differ: monolith=%s/%d Go=%s/%d", monolithBalance, monolithVersion, goBalance, goVersion)
	}
}

type csvPersistedRow struct {
	title, description, amount, date, walletID, categoryID, userID, source string
}

func multipartCSV(t *testing.T, content string) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="transactions.csv"`)
	header.Set("Content-Type", "text/csv")
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("create CSV file part: %v", err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatalf("write CSV contents: %v", err)
	}
	if err := writer.WriteField("walletId", csvParityWalletID); err != nil {
		t.Fatalf("write wallet id field: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close CSV multipart form: %v", err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func normalizeCSVResponse(t *testing.T, response map[string]any) []string {
	t.Helper()
	delete(response, "timestamp")
	data, ok := response["data"].(map[string]any)
	if !ok {
		t.Fatalf("CSV response has no data object: %#v", response)
	}
	results, ok := data["results"].([]any)
	if !ok {
		t.Fatalf("CSV response has no row results: %#v", data)
	}
	ids := make([]string, 0, 2)
	for _, item := range results {
		row := item.(map[string]any)
		if row["success"] == true {
			id, _ := row["transactionId"].(string)
			ids = append(ids, id)
			delete(row, "transactionId")
		}
	}
	return ids
}

func persistedCSVTransactions(t *testing.T, pool *pgxpool.Pool, ids []string) []csvPersistedRow {
	t.Helper()
	rows := make([]csvPersistedRow, 0, len(ids))
	for index, id := range ids {
		table := "expenses"
		if index == 1 {
			table = "incomes"
		}
		var row csvPersistedRow
		query := `SELECT title,COALESCE(description,''),amount::text,date::text,wallet_id::text,category_id::text,user_id::text,source FROM ` + table + ` WHERE id=$1::uuid`
		if err := pool.QueryRow(context.Background(), query, id).Scan(&row.title, &row.description, &row.amount, &row.date,
			&row.walletID, &row.categoryID, &row.userID, &row.source); err != nil {
			t.Fatalf("read persisted CSV transaction %s: %v", id, err)
		}
		rows = append(rows, row)
	}
	return rows
}

func csvWalletState(t *testing.T, pool *pgxpool.Pool) (string, int64) {
	t.Helper()
	var balance string
	var version int64
	if err := pool.QueryRow(context.Background(), `SELECT balance::text,version FROM wallets WHERE id=$1::uuid`, csvParityWalletID).Scan(&balance, &version); err != nil {
		t.Fatalf("read CSV parity wallet state: %v", err)
	}
	return balance, version
}
