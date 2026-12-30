package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/files"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load files database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve files database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open files database: %w", err)
	}
	defer pool.Close()
	bucket := os.Getenv("RECEIPT_STORAGE_BUCKET")
	s3Client := s3.NewFromConfig(awsConfig)
	storage := effects.NewS3ObjectStorage(s3Client, bucket)
	presignClient := effects.NewS3PresignClient(awsConfig)
	service := files.NewService(files.NewRepository(pool), receiptapp.UploadPresigner(effects.NewS3Adapter(presignClient, bucket)), receiptapp.FileObjectStore(storage), receiptapp.ImageModerator(effects.NewRekognitionModerator(rekognition.NewFromConfig(awsConfig), bucket)), 15*time.Minute)
	lambda.Start(files.NewHandler(service, logging.New(), idempotency.Middleware{Pool: pool}).Handle)
	return nil
}
