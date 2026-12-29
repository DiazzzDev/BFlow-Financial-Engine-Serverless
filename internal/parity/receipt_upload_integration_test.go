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
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/diazzzdev/bflow-serverless/internal/files"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
	"github.com/jackc/pgx/v5/pgxpool"
)

const parityReceiptWallet = "00000000-0000-4000-8000-000000000201"

func TestDirectReceiptUploadMatchesMonolith(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDatabaseURL := os.Getenv("PARITY_DATABASE_URL")
	goDatabaseURL := os.Getenv("PARITY_WRITE_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	s3Endpoint := os.Getenv("PARITY_S3_ENDPOINT")
	if monolithURL == "" || monolithDatabaseURL == "" || goDatabaseURL == "" || s3Endpoint == "" {
		t.Fatal("isolated monolith, both parity database URLs, and PARITY_S3_ENDPOINT are required")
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

	awsConfig := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local-only", "local-only", "")}
	s3Client := s3.NewFromConfig(awsConfig, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(s3Endpoint)
	})
	storage := effects.NewS3ObjectStorage(s3Client, "bflow-parity-unused")
	fileService := files.NewService(files.NewRepository(goPool), nil, receiptapp.FileObjectStore(storage), nil, 15*time.Minute)
	receiptService := receipts.NewService(receipts.NewRepository(goPool, goPool), parityReceiptPublisher{}, receiptapp.ReceiptObjectCleaner(storage), nil,
		receiptapp.DirectReceiptFileUploader(fileService))
	handler := receipts.NewHandler(receiptService, nil, nil)

	content := []byte("%PDF-1.4\nBFlow isolated receipt parity fixture\n%%EOF\n")
	requestBody, contentType := multipartReceipt(t, "parity-receipt.pdf", "application/pdf", content, parityReceiptWallet)
	token, err := SignAccessToken(privateKey, issuer, "parity-owner", clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	goResponse, err := handler.Handle(ctx, events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: "POST /api/v1/receipts/upload", RawPath: "/api/v1/receipts/upload",
		Headers: map[string]string{"content-type": contentType, "accept-language": "en"},
		Body:    base64.StdEncoding.EncodeToString(requestBody), IsBase64Encoded: true,
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: "POST /api/v1/receipts/upload",
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodPost, Path: "/api/v1/receipts/upload"},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "parity-owner", "token_use": "access", "client_id": clientID},
			}}},
	})
	if err != nil {
		t.Fatalf("call Go direct receipt upload: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, monolithURL+"/api/v1/receipts/upload", bytes.NewReader(requestBody))
	if err != nil {
		t.Fatalf("create monolith receipt upload request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept-Language", "en")
	monolithResponse, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("call monolith direct receipt upload: %v", err)
	}
	defer monolithResponse.Body.Close()
	monolithBody, err := io.ReadAll(monolithResponse.Body)
	if err != nil {
		t.Fatalf("read monolith receipt upload response: %v", err)
	}
	if goResponse.StatusCode != monolithResponse.StatusCode {
		t.Fatalf("HTTP status differs: monolith=%d Go=%d monolith_body=%s Go_body=%s", monolithResponse.StatusCode, goResponse.StatusCode, monolithBody, goResponse.Body)
	}
	if goResponse.StatusCode != http.StatusCreated {
		t.Fatalf("receipt upload returned HTTP %d: %s", goResponse.StatusCode, goResponse.Body)
	}

	var monolithJSON, goJSON map[string]any
	if err := json.Unmarshal(monolithBody, &monolithJSON); err != nil {
		t.Fatalf("decode monolith receipt response: %v", err)
	}
	if err := json.Unmarshal([]byte(goResponse.Body), &goJSON); err != nil {
		t.Fatalf("decode Go receipt response: %v", err)
	}
	monolithReceiptID, monolithFileID := normalizeReceiptUploadResponse(t, monolithJSON)
	goReceiptID, goFileID := normalizeReceiptUploadResponse(t, goJSON)
	if !reflect.DeepEqual(monolithJSON, goJSON) {
		monolithBody, _ = json.Marshal(monolithJSON)
		goBody, _ := json.Marshal(goJSON)
		t.Fatalf("JSON differs\nmonolith: %s\nGo:       %s", monolithBody, goBody)
	}
	monolithRows := assertReceiptUploadRows(t, monolithPool, monolithReceiptID, monolithFileID)
	goRows := assertReceiptUploadRows(t, goPool, goReceiptID, goFileID)
	if !reflect.DeepEqual(monolithRows, goRows) {
		t.Fatalf("persisted rows differ: monolith=%+v Go=%+v", monolithRows, goRows)
	}
}

type parityReceiptPublisher struct{}

func (parityReceiptPublisher) Publish(context.Context, string) error { return nil }

type receiptUploadRows struct {
	userID, walletID, receiptStatus           string
	originalFilename, contentType, fileStatus string
	sizeBytes                                 int64
}

func assertReceiptUploadRows(t *testing.T, pool *pgxpool.Pool, receiptID, fileID string) receiptUploadRows {
	t.Helper()
	var rows receiptUploadRows
	if err := pool.QueryRow(context.Background(), `SELECT user_id::text,wallet_id::text,status FROM receipt_uploads WHERE id=$1::uuid`, receiptID).
		Scan(&rows.userID, &rows.walletID, &rows.receiptStatus); err != nil {
		t.Fatalf("read persisted receipt row %s: %v", receiptID, err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT original_filename,content_type,size_bytes,status FROM stored_files WHERE id=$1::uuid`, fileID).
		Scan(&rows.originalFilename, &rows.contentType, &rows.sizeBytes, &rows.fileStatus); err != nil {
		t.Fatalf("read persisted stored file row %s: %v", fileID, err)
	}
	if rows.userID != "00000000-0000-4000-8000-000000000101" || rows.walletID != parityReceiptWallet || rows.receiptStatus != "RECEIVED" ||
		rows.originalFilename != "parity-receipt.pdf" || rows.contentType != "application/pdf" || rows.fileStatus != "UPLOADED" {
		t.Fatalf("unexpected persisted receipt rows: %+v", rows)
	}
	if rows.sizeBytes <= 0 {
		t.Fatalf("stored file has invalid size: %+v", rows)
	}
	return rows
}

func multipartReceipt(t *testing.T, filename, contentType string, content []byte, walletID string) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	partHeader.Set("Content-Type", contentType)
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		t.Fatalf("create receipt multipart part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write receipt fixture: %v", err)
	}
	if err := writer.WriteField("walletId", walletID); err != nil {
		t.Fatalf("write wallet id form value: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close receipt multipart form: %v", err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func normalizeReceiptUploadResponse(t *testing.T, response map[string]any) (string, string) {
	t.Helper()
	delete(response, "timestamp")
	data, ok := response["data"].(map[string]any)
	if !ok {
		t.Fatalf("receipt response has no data object: %#v", response)
	}
	receiptID, _ := data["id"].(string)
	fileID, _ := data["fileId"].(string)
	if receiptID == "" || fileID == "" {
		t.Fatalf("receipt response lacks identifiers: %#v", data)
	}
	delete(data, "id")
	delete(data, "fileId")
	delete(data, "createdAt")
	return receiptID, fileID
}
