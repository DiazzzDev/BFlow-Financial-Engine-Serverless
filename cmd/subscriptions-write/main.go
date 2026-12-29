package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/polarclient"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/subscriptions"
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
		return fmt.Errorf("load subscriptions database URL: %w", err)
	}
	accessToken, err := secrets.Value(ctx, "POLAR_ACCESS_TOKEN", "POLAR_ACCESS_TOKEN_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load Polar API access token: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS config: %w", err)
	}
	parameterStore := ssm.NewFromConfig(awsConfig)
	dsn, err = secrets.Resolve(ctx, parameterStore, dsn)
	if err != nil {
		return fmt.Errorf("resolve subscriptions database URL: %w", err)
	}
	accessToken, err = secrets.Resolve(ctx, parameterStore, accessToken)
	if err != nil {
		return fmt.Errorf("resolve Polar API access token: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open subscriptions database: %w", err)
	}
	defer pool.Close()
	provider := subscriptions.NewPolarProvider(polarclient.New(os.Getenv("POLAR_ENVIRONMENT"), accessToken, nil), os.Getenv("POLAR_PRODUCT_ID_PRO_MONTHLY"), os.Getenv("POLAR_PRODUCT_ID_PRO_YEARLY"), os.Getenv("POLAR_APP_BASE_URL"))
	handler := subscriptions.NewHandler(subscriptions.NewService(subscriptions.NewRepository(pool), provider), pool, logging.New())
	lambda.Start(handler.Handle)
	return nil
}
