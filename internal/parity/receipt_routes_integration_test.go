//go:build integration

package parity

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	qDReceiptFileID        = "00000000-0000-4000-8000-000000009401"
	qDReceiptPendingFileID = "00000000-0000-4000-8000-000000009402"
	qDReceiptDiscardFileID = "00000000-0000-4000-8000-000000009403"
	qDReceiptPendingID     = "00000000-0000-4000-8000-000000009410"
	qDReceiptDiscardID     = "00000000-0000-4000-8000-000000009411"
)

type qDReceiptPublisher struct{}

func (qDReceiptPublisher) Publish(context.Context, string) error { return nil }

func TestReceiptRegisterAndNotReadyConfirmationMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithDB := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_DATABASE_URL"))
	goDB := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_DATABASE_URL"))
	goAdmin := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_ADMIN_DATABASE_URL"))
	ownerID := qDUserID(t, ctx, monolithDB)
	if goOwnerID := qDUserID(t, ctx, goAdmin); ownerID != goOwnerID {
		t.Fatalf("receipt fixture user differs: monolith=%s Go=%s", ownerID, goOwnerID)
	}
	seedQDReceiptFile(t, ctx, monolithDB, qDReceiptFileID, ownerID)
	seedQDReceiptFile(t, ctx, goAdmin, qDReceiptFileID, ownerID)
	seedQDReceiptFile(t, ctx, monolithDB, qDReceiptPendingFileID, ownerID)
	seedQDReceiptFile(t, ctx, goAdmin, qDReceiptPendingFileID, ownerID)
	seedQDReceiptFile(t, ctx, monolithDB, qDReceiptDiscardFileID, ownerID)
	seedQDReceiptFile(t, ctx, goAdmin, qDReceiptDiscardFileID, ownerID)
	seedQDPendingReceipt(t, ctx, monolithDB, qDReceiptPendingID, qDReceiptPendingFileID, ownerID)
	seedQDPendingReceipt(t, ctx, goAdmin, qDReceiptPendingID, qDReceiptPendingFileID, ownerID)
	seedQDPendingReceipt(t, ctx, monolithDB, qDReceiptDiscardID, qDReceiptDiscardFileID, ownerID)
	seedQDPendingReceipt(t, ctx, goAdmin, qDReceiptDiscardID, qDReceiptDiscardFileID, ownerID)
	t.Cleanup(func() {
		cleanupQDReceiptFiles(t, ctx, monolithDB)
		cleanupQDReceiptFiles(t, ctx, goAdmin)
	})
	endpoint := strings.TrimSpace(requiredQDErrorEnv(t, "PARITY_S3_ENDPOINT"))
	resetQDS3Stub(t)
	awsConfig := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local-only", "local-only", "")}
	s3Client := s3.NewFromConfig(awsConfig, func(options *s3.Options) { options.BaseEndpoint = aws.String(endpoint) })
	storage := effects.NewS3ObjectStorage(s3Client, "bflow-parity-unused")
	writer := transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB))
	service := receipts.NewService(receipts.NewRepository(goDB, goDB), qDReceiptPublisher{}, receiptapp.ReceiptObjectCleaner(storage), receiptapp.NewTransactionCreator(writer), nil)
	handler := receipts.NewHandler(service, nil, nil)
	body := `{"fileId":"` + qDReceiptFileID + `","walletId":"` + qDParityWalletID + `"}`
	assertQDEndpointParity(t, handler, "POST", "/api/v1/receipts", "POST /api/v1/receipts", "", body, "parity-owner", nil, nil, normalizeQDReceiptResponse)
	assertQDReceiptRows(t, ctx, monolithDB, qDReceiptFileID, ownerID)
	assertQDReceiptRows(t, ctx, goAdmin, qDReceiptFileID, ownerID)
	statusPath := "/api/v1/receipts/" + qDReceiptPendingID
	assertQDEndpointParity(t, handler, "GET", statusPath, "GET /api/v1/receipts/{id}", "", "", "parity-owner", map[string]string{"id": qDReceiptPendingID}, nil, normalizeQDReceiptResponse)
	confirmPath := "/api/v1/receipts/" + qDReceiptPendingID + "/confirm"
	confirmBody := `{"type":"EXPENSE","title":"Q-D pending receipt","amount":12.50,"date":"2026-12-29"}`
	assertQDEndpointParity(t, handler, "POST", confirmPath, "POST /api/v1/receipts/{id}/confirm", "", confirmBody, "parity-owner", map[string]string{"id": qDReceiptPendingID}, nil)
	discardKey := "users/" + ownerID + "/q-d-" + qDReceiptDiscardFileID + ".pdf"
	if _, err := s3Client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String("bflow-parity-unused"), Key: aws.String(discardKey), Body: strings.NewReader("receipt discard parity")}); err != nil {
		t.Fatalf("seed receipt discard object: %v", err)
	}
	discardPath := "/api/v1/receipts/" + qDReceiptDiscardID
	assertQDEndpointParity(t, handler, "DELETE", discardPath, "DELETE /api/v1/receipts/{id}", "", "", "parity-owner", map[string]string{"id": qDReceiptDiscardID}, nil)
	assertQDReceiptStatus(t, ctx, monolithDB, qDReceiptDiscardID, "DISCARDED")
	assertQDReceiptStatus(t, ctx, goAdmin, qDReceiptDiscardID, "DISCARDED")
	assertQDS3ObjectDeleted(t, discardKey)
}

func seedQDReceiptFile(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fileID, userID string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO stored_files(id,user_id,object_key,original_filename,content_type,size_bytes,status,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,'q-d-receipt.pdf','application/pdf',64,'UPLOADED',now(),now())`, fileID, userID, "users/"+userID+"/q-d-"+fileID+".pdf")
	if err != nil {
		t.Fatalf("insert Q-D stored file: %v", err)
	}
}

func seedQDPendingReceipt(t *testing.T, ctx context.Context, pool *pgxpool.Pool, receiptID, fileID, userID string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO receipt_uploads(id,user_id,stored_file_id,wallet_id,status,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'RECEIVED',now(),now())`, receiptID, userID, fileID, qDParityWalletID)
	if err != nil {
		t.Fatalf("insert Q-D pending receipt: %v", err)
	}
}

func normalizeQDReceiptResponse(response map[string]any) {
	data, ok := response["data"].(map[string]any)
	if !ok {
		return
	}
	delete(data, "id")
	delete(data, "createdAt")
}

func assertQDReceiptStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, receiptID, expected string) {
	t.Helper()
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM receipt_uploads WHERE id=$1::uuid`, receiptID).Scan(&status); err != nil {
		t.Fatalf("read receipt status %s: %v", receiptID, err)
	}
	if status != expected {
		t.Fatalf("receipt status=%s, want %s", status, expected)
	}
}

func assertQDS3ObjectDeleted(t *testing.T, key string) {
	t.Helper()
	response, err := http.Get(strings.TrimRight(requiredQDErrorEnv(t, "PARITY_S3_STUB_CONTROL_URL"), "/") + "/__deleted")
	if err != nil {
		t.Fatalf("read isolated S3 delete log: %v", err)
	}
	defer response.Body.Close()
	var deleted []string
	if err := json.NewDecoder(response.Body).Decode(&deleted); err != nil {
		t.Fatalf("decode isolated S3 delete log: %v", err)
	}
	for _, value := range deleted {
		if value == key {
			return
		}
	}
	t.Fatalf("isolated S3 delete log does not include %q: %v", key, deleted)
}

func resetQDS3Stub(t *testing.T) {
	t.Helper()
	response, err := http.Post(strings.TrimRight(requiredQDErrorEnv(t, "PARITY_S3_STUB_CONTROL_URL"), "/")+"/__reset", "", nil)
	if err != nil {
		t.Fatalf("reset isolated S3 stub: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("reset isolated S3 stub status=%d, want 204", response.StatusCode)
	}
}

func assertQDReceiptRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fileID, ownerID string) {
	t.Helper()
	var receiptOwner, receiptFile, walletID, status string
	if err := pool.QueryRow(ctx, `SELECT user_id::text,stored_file_id::text,wallet_id::text,status FROM receipt_uploads WHERE stored_file_id=$1::uuid`, fileID).
		Scan(&receiptOwner, &receiptFile, &walletID, &status); err != nil {
		t.Fatalf("read Q-D registered receipt: %v", err)
	}
	if receiptOwner != ownerID || receiptFile != fileID || walletID != qDParityWalletID || status != "RECEIVED" {
		t.Fatalf("registered receipt row=%s/%s/%s/%s", receiptOwner, receiptFile, walletID, status)
	}
}

func cleanupQDReceiptFiles(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	fileIDs := []string{qDReceiptFileID, qDReceiptPendingFileID, qDReceiptDiscardFileID}
	if _, err := pool.Exec(ctx, `DELETE FROM receipt_uploads WHERE stored_file_id=ANY($1::uuid[])`, fileIDs); err != nil {
		t.Errorf("remove Q-D receipt rows: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM stored_files WHERE id=ANY($1::uuid[])`, fileIDs); err != nil {
		t.Errorf("remove Q-D receipt file rows: %v", err)
	}
}
