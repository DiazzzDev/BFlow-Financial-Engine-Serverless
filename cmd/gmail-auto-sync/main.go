package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/gmail"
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
	secretARN, err := requiredEnv("GMAIL_OAUTH_SECRET_ARN")
	if err != nil {
		return err
	}
	apiBaseURL, err := requiredEnv("GMAIL_API_BASE_URL")
	if err != nil {
		return err
	}
	frontendURL, err := requiredEnv("APP_FRONTEND_URL")
	if err != nil {
		return err
	}
	importQueueURL, err := requiredEnv("GMAIL_IMPORT_QUEUE_URL")
	if err != nil {
		return err
	}
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load Gmail auto-sync database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve Gmail auto-sync database URL: %w", err)
	}
	clientID, clientSecret, err := gmail.LoadOAuthCredentials(ctx, secretsmanager.NewFromConfig(awsConfig), secretARN)
	if err != nil {
		return fmt.Errorf("load Gmail OAuth configuration: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open Gmail auto-sync database: %w", err)
	}
	defer pool.Close()
	repository := gmail.NewRepository(pool)
	oauth := gmail.NewOAuthClient(repository, gmail.NewTokenCipher(kms.NewFromConfig(awsConfig)), gmail.OAuthConfig{
		ClientID: clientID, ClientSecret: clientSecret, APIBaseURL: apiBaseURL, FrontendURL: frontendURL,
	}, nil)
	service := gmail.NewService(repository, oauth, gmail.NewGoogleAPIClient(nil, ""),
		gmail.NewSQSMessageQueue(sqs.NewFromConfig(awsConfig), importQueueURL), logging.New())
	lambda.Start(gmail.NewAutoSyncWorker(repository, service, logging.New()).Handle)
	return nil
}

func requiredEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}
