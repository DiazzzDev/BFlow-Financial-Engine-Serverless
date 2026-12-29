package main

import (
	"context"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/polar"
)

func main() {
	logger := logging.New()
	ctx := context.Background()

	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		logger.Error("load database connection secret", "error", err)
		os.Exit(1)
	}

	webhookSecret, err := secrets.Value(ctx, "POLAR_WEBHOOK_SECRET", "POLAR_WEBHOOK_SECRET_PARAMETER_NAME")
	if err != nil {
		logger.Error("load Polar webhook secret", "error", err)
		os.Exit(1)
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("load AWS configuration", "error", err)
		os.Exit(1)
	}
	parameterStore := ssm.NewFromConfig(cfg)

	dsn, err = secrets.Resolve(ctx, parameterStore, dsn)
	if err != nil {
		logger.Error("resolve database connection secret", "error", err)
		os.Exit(1)
	}
	webhookSecret, err = secrets.Resolve(ctx, parameterStore, webhookSecret)
	if err != nil {
		logger.Error("resolve Polar webhook secret", "error", err)
		os.Exit(1)
	}

	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		logger.Error("open Postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	handler := polar.NewHandler(polar.NewService(polar.NewRepository(pool), logger), webhookSecret, logger)
	lambda.Start(func(ctx context.Context, request events.LambdaFunctionURLRequest) (events.LambdaFunctionURLResponse, error) {
		return handler.Handle(ctx, request)
	})
}
