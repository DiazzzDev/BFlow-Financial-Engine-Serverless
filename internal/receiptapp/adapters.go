package receiptapp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/diazzzdev/bflow-serverless/internal/files"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgconn"
)

type runtimeDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type uploadPresigner struct{ adapter *effects.S3Adapter }

func UploadPresigner(adapter *effects.S3Adapter) files.Presigner {
	return uploadPresigner{adapter: adapter}
}

func (presigner uploadPresigner) PresignUpload(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	request, err := presigner.adapter.PresignUpload(ctx, key, contentType, ttl)
	return request.URL, err
}

type fileObjectStore struct{ storage *effects.S3ObjectStorage }

func FileObjectStore(storage *effects.S3ObjectStorage) files.ObjectStore {
	return fileObjectStore{storage: storage}
}

func (store fileObjectStore) Head(ctx context.Context, key string) (files.ObjectMetadata, bool, error) {
	metadata, found, err := store.storage.Head(ctx, key)
	return files.ObjectMetadata{ContentType: metadata.ContentType, SizeBytes: metadata.SizeBytes}, found, err
}

func (store fileObjectStore) Signature(ctx context.Context, key string) ([]byte, error) {
	return store.storage.Signature(ctx, key)
}

func (store fileObjectStore) Delete(ctx context.Context, key string) error {
	return store.storage.Delete(ctx, key)
}

type receiptObjectCleaner struct{ storage *effects.S3ObjectStorage }

func ReceiptObjectCleaner(storage *effects.S3ObjectStorage) interface {
	Delete(context.Context, string) error
} {
	return receiptObjectCleaner{storage: storage}
}

func (cleaner receiptObjectCleaner) Delete(ctx context.Context, key string) error {
	return cleaner.storage.Delete(ctx, key)
}

type imageModerator struct{ moderator *effects.RekognitionModerator }

func ImageModerator(moderator *effects.RekognitionModerator) files.Moderator {
	return imageModerator{moderator: moderator}
}

func (moderator imageModerator) Moderate(ctx context.Context, key string) error {
	return moderator.moderator.Moderate(ctx, key)
}

type textractAdapter struct{ adapter *effects.TextractAdapter }

func Textract(adapter *effects.TextractAdapter) receipts.Textract {
	return textractAdapter{adapter: adapter}
}

func (textract textractAdapter) StartExpenseAnalysis(ctx context.Context, key, token string) (string, error) {
	return textract.adapter.StartExpenseAnalysis(ctx, key, token)
}

func (textract textractAdapter) GetExpenseAnalysis(ctx context.Context, jobID string) ([]receipts.ExpenseField, error) {
	fields, err := textract.adapter.GetExpenseAnalysis(ctx, jobID)
	if err != nil {
		return nil, err
	}
	result := make([]receipts.ExpenseField, 0, len(fields))
	for _, field := range fields {
		result = append(result, receipts.ExpenseField{Type: field.Type, Value: field.Value, Confidence: field.Confidence})
	}
	return result, nil
}

func NewReceiptHandler(ctx context.Context, pool runtimeDatabase, beginner pg.Beginner, awsConfig aws.Config, bucket, queueURL string, logger *slog.Logger) (*receipts.Handler, error) {
	storage := effects.NewS3ObjectStorage(s3.NewFromConfig(awsConfig), bucket)
	writer := transactions.NewWriteService(transactions.NewWriteRepository(pool, beginner))
	notifier, _, err := effects.NewAWSNotificationDispatcher(ctx, awsConfig, transactions.NewWriteNotificationStore(pool), effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		return nil, fmt.Errorf("configure transaction notifications: %w", err)
	}
	repository := receipts.NewRepository(pool, beginner)
	service := receipts.NewService(repository, effects.NewSQSReceiptPublisher(sqs.NewFromConfig(awsConfig), queueURL), ReceiptObjectCleaner(storage), NewTransactionCreator(writer))
	return receipts.NewHandler(service, logger, notifier), nil
}
