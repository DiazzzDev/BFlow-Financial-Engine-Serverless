package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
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
		return fmt.Errorf("load write database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve write database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open write database: %w", err)
	}
	defer pool.Close()
	repository := transactions.NewWriteRepository(pool, pool)
	service := transactions.NewWriteService(repository)
	notifier, _, err := effects.NewAWSNotificationDispatcher(ctx, awsConfig, transactions.NewWriteNotificationStore(pool), effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		return fmt.Errorf("configure post-commit notification delivery: %w", err)
	}
	csvImport := transactions.NewCSVImportService(transactions.NewCSVImportRepository(pool), transactions.NewCSVImportBatchExecutor(pool, service))
	handler := transactions.NewWriteHandlerWithCSVImport(transactions.WriteHandlerConfig{
		Service: service, Middleware: idempotency.Middleware{Pool: pool}, Kind: "expense",
		Logger: logging.New(), Notifier: notifier, CSVImport: csvImport,
	})
	lambda.Start(handler.Handle)
	return nil
}
