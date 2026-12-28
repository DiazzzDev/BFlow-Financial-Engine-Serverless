package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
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
		return fmt.Errorf("load OCR database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve OCR database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open OCR database: %w", err)
	}
	defer pool.Close()
	adapter := effects.NewTextractAdapter(textract.NewFromConfig(awsConfig), os.Getenv("RECEIPT_STORAGE_BUCKET"), os.Getenv("RECEIPT_OCR_RESULTS_TOPIC_ARN"), os.Getenv("TEXTRACT_NOTIFICATION_ROLE_ARN"))
	service := receipts.NewOCRService(receipts.NewRepository(pool, pool), receiptapp.Textract(adapter))
	lambda.Start(service.HandleRequests)
	return nil
}
