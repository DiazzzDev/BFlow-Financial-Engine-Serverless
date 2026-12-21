package main

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/wallets"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	logger := logging.New()
	ctx := context.Background()
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load database connection secret: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve database connection secret: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open Postgres pool: %w", err)
	}
	defer pool.Close()

	repository := wallets.NewRepository(pool)
	activityRepository := wallets.NewActivityRepository(pool)
	resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
		return authz.ResolveUserID(ctx, pool, subject, operation)
	}
	requireWalletMember := func(ctx context.Context, userID, walletID string) error {
		return authz.RequireWalletMember(ctx, pool, userID, walletID)
	}
	service := wallets.NewService(repository, activityRepository, resolveUser, requireWalletMember)
	handler := wallets.NewHandler(service, logger)
	lambda.Start(handler.Handle)
	return nil
}
