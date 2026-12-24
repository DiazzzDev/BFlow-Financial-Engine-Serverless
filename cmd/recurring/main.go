package main

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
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
	service := recurring.NewService(recurring.NewRepository(pool, pool), creator, logging.New())
	lambda.Start(recurring.NewHandler(service).Handle)
	return nil
}
