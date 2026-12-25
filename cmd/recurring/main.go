package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/recurring"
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
		return fmt.Errorf("load recurring database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve recurring database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open recurring database: %w", err)
	}
	defer pool.Close()
	writer := transactions.NewWriteService(transactions.NewWriteRepository(pool, pool))
	creator := transactionCreator{service: writer}
	notifier, failureMailer, err := effects.NewAWSNotificationDispatcher(ctx, awsConfig, transactions.NewWriteNotificationStore(pool), effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		return fmt.Errorf("configure recurring notification delivery: %w", err)
	}
	service := recurring.NewServiceWithEffects(recurring.NewRepository(pool, pool), creator, logging.New(), notifier, failureMailer)
	lambda.Start(recurring.NewHandler(service).Handle)
	return nil
}
