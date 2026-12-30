package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/maintenance"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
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
		return fmt.Errorf("load maintenance database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve maintenance database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open maintenance database: %w", err)
	}
	defer pool.Close()
	bucket := os.Getenv("RECEIPT_STORAGE_BUCKET")
	if bucket == "" {
		return fmt.Errorf("RECEIPT_STORAGE_BUCKET is required for maintenance jobs")
	}
	userPoolID := os.Getenv("COGNITO_USER_POOL_ID")
	if userPoolID == "" {
		return fmt.Errorf("COGNITO_USER_POOL_ID is required for account hard deletion")
	}
	accountHardDeletionEnabled, err := accountHardDeletionEnabledFromEnv()
	if err != nil {
		return err
	}
	storage := effects.NewS3ObjectStorage(s3.NewFromConfig(awsConfig), bucket)
	cognito := effects.NewCognitoAdapter(cognitoidentityprovider.NewFromConfig(awsConfig), userPoolID)
	service := maintenance.NewServiceWithAccountDeletion(maintenance.NewRepository(pool, pool), storage, cognito)
	handler := maintenance.NewHandlerWithConfig(service, logging.New(), joblock.New(pool), accountHardDeletionEnabled)
	lambda.Start(handler.Handle)
	return nil
}
