//go:build integration

package parity

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/diazzzdev/bflow-serverless/internal/files"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPresignedFileUploadAndCompletionMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDSN, goDSN := os.Getenv("PARITY_DATABASE_URL"), os.Getenv("PARITY_WRITE_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	s3Endpoint := os.Getenv("PARITY_S3_ENDPOINT")
	if monolithURL == "" || monolithDSN == "" || goDSN == "" || issuer == "" || clientID == "" || keyPath == "" || s3Endpoint == "" {
		t.Fatal("isolated monolith, parity databases, signing key, and S3 endpoint are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	token, err := SignAccessToken(privateKey, issuer, "parity-owner", clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	monolithDB := qDOpenPool(t, ctx, monolithDSN)
	goDB := qDOpenPool(t, ctx, goDSN)
	awsConfig := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local-only", "local-only", "")}
	s3Client := s3.NewFromConfig(awsConfig, func(options *s3.Options) { options.BaseEndpoint = aws.String(s3Endpoint) })
	storage := effects.NewS3ObjectStorage(s3Client, "bflow-parity-unused")
	service := files.NewService(files.NewRepository(goDB), receiptapp.UploadPresigner(effects.NewS3Adapter(effects.NewS3PresignClient(awsConfig), "bflow-parity-unused")),
		receiptapp.FileObjectStore(storage), qDNoopFileModerator{}, 15*time.Minute)
	handler := files.NewHandler(service, nil, idempotency.Middleware{Pool: goDB})
	const filename = "q-d-lifecycle.pdf"
	idempotencyKey := "q-d-file-lifecycle-presign-" + qDNewUUID(t)
	content := []byte("%PDF-1.4\nQ-D isolated upload lifecycle\n%%EOF\n")
	body := fmt.Sprintf(`{"originalFilename":%q,"contentType":"application/pdf","sizeBytes":%d}`, filename, len(content))
	goMissingKey := callQDFileHandler(t, handler, http.MethodPost, "/api/v1/files/presigned-upload", "POST /api/v1/files/presigned-upload", body, "", token, clientID, "")
	monoMissingKey := callQDMonolith(t, monolithURL, http.MethodPost, "/api/v1/files/presigned-upload", body, token, "")
	if goMissingKey.StatusCode != http.StatusBadRequest || goMissingKey.StatusCode != monoMissingKey.StatusCode {
		t.Fatalf("missing idempotency key status differs: monolith=%d Go=%d", monoMissingKey.StatusCode, goMissingKey.StatusCode)
	}
	assertQDEqualError(t, decodeQDJSON(t, string(monoMissingKey.Body)), decodeQDJSON(t, goMissingKey.Body))

	goUpload := callQDFileHandler(t, handler, http.MethodPost, "/api/v1/files/presigned-upload", "POST /api/v1/files/presigned-upload", body, "", token, clientID, idempotencyKey)
	monoUpload := callQDMonolith(t, monolithURL, http.MethodPost, "/api/v1/files/presigned-upload", body, token, idempotencyKey)
	if goUpload.StatusCode != monoUpload.StatusCode || goUpload.StatusCode != http.StatusCreated {
		t.Fatalf("presign status differs: monolith=%d Go=%d monolith=%s Go=%s", monoUpload.StatusCode, goUpload.StatusCode, monoUpload.Body, goUpload.Body)
	}
	goUploadJSON, monoUploadJSON := decodeQDJSON(t, goUpload.Body), decodeQDJSON(t, string(monoUpload.Body))
	assertQDEqualEnvelope(t, monoUploadJSON, goUploadJSON)
	goUploadData, monoUploadData := qDData(t, goUploadJSON), qDData(t, monoUploadJSON)
	goFile, monoFile := qDString(t, goUploadData, "fileId"), qDString(t, monoUploadData, "fileId")
	goKey, monoKey := qDString(t, goUploadData, "objectKey"), qDString(t, monoUploadData, "objectKey")
	t.Cleanup(func() {
		for _, pair := range [][2]string{{goFile, goKey}, {monoFile, monoKey}} {
			if err := storage.Delete(ctx, pair[1]); err != nil {
				t.Errorf("delete isolated parity object: %v", err)
			}
		}
		if _, err := goDB.Exec(ctx, `DELETE FROM stored_files WHERE id=$1::uuid`, goFile); err != nil {
			t.Errorf("delete Go parity file row: %v", err)
		}
		if _, err := monolithDB.Exec(ctx, `DELETE FROM stored_files WHERE id=$1::uuid`, monoFile); err != nil {
			t.Errorf("delete monolith parity file row: %v", err)
		}
		for _, pool := range []*pgxpool.Pool{goDB, monolithDB} {
			if _, err := pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE idempotency_key=$1`, idempotencyKey); err != nil {
				t.Errorf("delete isolated idempotency record: %v", err)
			}
		}
	})
	for _, data := range []map[string]any{goUploadData, monoUploadData} {
		if qDString(t, data, "uploadUrl") == "" || !strings.HasPrefix(qDString(t, data, "objectKey"), "users/00000000-0000-4000-8000-000000000101/") {
			t.Fatalf("presign response lacks an upload URL or owner-scoped object key: %#v", data)
		}
		if !reflect.DeepEqual(data["requiredHeaders"], map[string]any{"Content-Type": "application/pdf"}) {
			t.Fatalf("unexpected required headers: %#v", data["requiredHeaders"])
		}
	}
	goUploadReplay := callQDFileHandler(t, handler, http.MethodPost, "/api/v1/files/presigned-upload", "POST /api/v1/files/presigned-upload", body, "", token, clientID, idempotencyKey)
	monoUploadReplay := callQDMonolith(t, monolithURL, http.MethodPost, "/api/v1/files/presigned-upload", body, token, idempotencyKey)
	if goUploadReplay.Body != goUpload.Body || string(monoUploadReplay.Body) != string(monoUpload.Body) {
		t.Fatalf("presign idempotent replay differs: first Go=%s replay Go=%s first monolith=%s replay monolith=%s", goUpload.Body, goUploadReplay.Body, monoUpload.Body, monoUploadReplay.Body)
	}
	conflictingBody := fmt.Sprintf(`{"originalFilename":%q,"contentType":"application/pdf","sizeBytes":%d}`, filename, len(content)+1)
	goConflict := callQDFileHandler(t, handler, http.MethodPost, "/api/v1/files/presigned-upload", "POST /api/v1/files/presigned-upload", conflictingBody, "", token, clientID, idempotencyKey)
	monoConflict := callQDMonolith(t, monolithURL, http.MethodPost, "/api/v1/files/presigned-upload", conflictingBody, token, idempotencyKey)
	if goConflict.StatusCode != monoConflict.StatusCode || goConflict.StatusCode != http.StatusConflict {
		t.Fatalf("presign idempotency conflict differs: monolith=%d Go=%d monolith_body=%s Go_body=%s", monoConflict.StatusCode, goConflict.StatusCode, monoConflict.Body, goConflict.Body)
	}
	assertQDEqualError(t, decodeQDJSON(t, string(monoConflict.Body)), decodeQDJSON(t, goConflict.Body))
	for _, pair := range [][2]string{{goFile, goKey}, {monoFile, monoKey}} {
		if err := qDPutObject(t, s3Endpoint, pair[1], content); err != nil {
			t.Fatalf("put isolated file object: %v", err)
		}
	}

	goCompletePath, monoCompletePath := "/api/v1/files/"+goFile+"/complete", "/api/v1/files/"+monoFile+"/complete"
	goComplete := callQDFileHandler(t, handler, http.MethodPost, goCompletePath, "POST /api/v1/files/{id}/complete", "", goFile, token, clientID, "")
	monoComplete := callQDMonolith(t, monolithURL, http.MethodPost, monoCompletePath, "", token, "")
	if goComplete.StatusCode != monoComplete.StatusCode || goComplete.StatusCode != http.StatusOK {
		t.Fatalf("completion status differs: monolith=%d Go=%d monolith=%s Go=%s", monoComplete.StatusCode, goComplete.StatusCode, monoComplete.Body, goComplete.Body)
	}
	goCompleteJSON, monoCompleteJSON := decodeQDJSON(t, goComplete.Body), decodeQDJSON(t, string(monoComplete.Body))
	goCompleteJSON["path"], monoCompleteJSON["path"] = "/api/v1/files/{id}/complete", "/api/v1/files/{id}/complete"
	assertQDEqualEnvelope(t, monoCompleteJSON, goCompleteJSON)
	goCompleteData, monoCompleteData := qDData(t, goCompleteJSON), qDData(t, monoCompleteJSON)
	for _, data := range []map[string]any{goCompleteData, monoCompleteData} {
		delete(data, "id")
		delete(data, "objectKey")
		delete(data, "createdAt")
	}
	if !reflect.DeepEqual(monoCompleteData, goCompleteData) {
		t.Fatalf("completed file details differ: monolith=%#v Go=%#v", monoCompleteData, goCompleteData)
	}
	assertQDStoredFile(t, ctx, monolithDB, monoFile, "UPLOADED")
	assertQDStoredFile(t, ctx, goDB, goFile, "UPLOADED")
}

type qDNoopFileModerator struct{}

func (qDNoopFileModerator) Moderate(context.Context, string) error { return nil }

func callQDFileHandler(t *testing.T, handler qDHTTPHandler, method, path, routeKey, body, fileID, token, clientID, idempotencyKey string) events.APIGatewayV2HTTPResponse {
	t.Helper()
	parameters := map[string]string{}
	if fileID != "" {
		parameters["id"] = fileID
	}
	claims := map[string]string{"sub": "parity-owner", "token_use": "access", "client_id": clientID}
	response, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: routeKey, RawPath: path, PathParameters: parameters,
		Headers: map[string]string{"content-type": "application/json", "accept-language": "en", "idempotency-key": idempotencyKey}, Body: body,
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: routeKey,
			HTTP:       events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: claims}}},
	})
	if err != nil {
		t.Fatalf("call Go file route %s %s: %v", method, path, err)
	}
	return response
}

type qDHTTPResult struct {
	StatusCode int
	Body       []byte
}

func callQDMonolith(t *testing.T, baseURL string, method string, path string, body string, token string, idempotencyKey string) qDHTTPResult {
	t.Helper()
	request, err := http.NewRequest(method, baseURL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create monolith request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept-Language", "en")
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("call monolith file route: %v", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read monolith file response: %v", err)
	}
	return qDHTTPResult{StatusCode: response.StatusCode, Body: responseBody}
}

func decodeQDJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var response map[string]any
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatalf("decode Q-D response JSON: %v", err)
	}
	return response
}

func assertQDEqualEnvelope(t *testing.T, monolith, goResponse map[string]any) {
	t.Helper()
	monolith = cloneQDJSON(t, monolith)
	goResponse = cloneQDJSON(t, goResponse)
	for _, response := range []map[string]any{monolith, goResponse} {
		delete(response, "timestamp")
	}
	for _, response := range []map[string]any{monolith, goResponse} {
		delete(qDData(t, response), "fileId")
		delete(qDData(t, response), "uploadUrl")
		delete(qDData(t, response), "objectKey")
		delete(qDData(t, response), "expiresAt")
		delete(qDData(t, response), "id")
		delete(qDData(t, response), "createdAt")
	}
	if !reflect.DeepEqual(monolith, goResponse) {
		monolithBody, _ := json.Marshal(monolith)
		goBody, _ := json.Marshal(goResponse)
		t.Fatalf("file endpoint envelopes differ: monolith=%s Go=%s", monolithBody, goBody)
	}
}

func cloneQDJSON(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("copy Q-D JSON response: %v", err)
	}
	var copy map[string]any
	if err := json.Unmarshal(encoded, &copy); err != nil {
		t.Fatalf("decode copied Q-D JSON response: %v", err)
	}
	return copy
}

func assertQDEqualError(t *testing.T, monolith, goResponse map[string]any) {
	t.Helper()
	delete(monolith, "timestamp")
	delete(goResponse, "timestamp")
	if !reflect.DeepEqual(monolith, goResponse) {
		monolithBody, _ := json.Marshal(monolith)
		goBody, _ := json.Marshal(goResponse)
		t.Fatalf("file error envelopes differ: monolith=%s Go=%s", monolithBody, goBody)
	}
}

func qDData(t *testing.T, response map[string]any) map[string]any {
	t.Helper()
	data, ok := response["data"].(map[string]any)
	if !ok {
		t.Fatalf("Q-D response lacks data object: %#v", response)
	}
	return data
}

func qDString(t *testing.T, response map[string]any, key string) string {
	t.Helper()
	value, ok := response[key].(string)
	if !ok || value == "" {
		t.Fatalf("Q-D response lacks string field %q: %#v", key, response)
	}
	return value
}

func qDPutObject(t *testing.T, s3Endpoint, key string, content []byte) error {
	t.Helper()
	request, err := http.NewRequest(http.MethodPut, strings.TrimRight(s3Endpoint, "/")+"/bflow-parity-unused/"+key, bytes.NewReader(content))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/pdf")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("isolated S3 stub PUT status %d", response.StatusCode)
	}
	return nil
}

func assertQDStoredFile(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fileID, status string) {
	t.Helper()
	var actual string
	if err := pool.QueryRow(ctx, `SELECT status FROM stored_files WHERE id=$1::uuid`, fileID).Scan(&actual); err != nil || actual != status {
		t.Fatalf("stored file status=%q want=%q err=%v", actual, status, err)
	}
}
