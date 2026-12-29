package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/gmail"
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
	queueURL := os.Getenv("GMAIL_AUTO_SYNC_QUEUE_URL")
	if queueURL == "" {
		return fmt.Errorf("GMAIL_AUTO_SYNC_QUEUE_URL is required")
	}
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load Gmail jobs database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve Gmail jobs database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open Gmail jobs database: %w", err)
	}
	defer pool.Close()
	repository := gmail.NewRepository(pool)
	queue := gmail.NewAutoSyncSQSQueue(sqs.NewFromConfig(awsConfig), queueURL)
	handler := gmail.NewJobHandler(repository, joblock.New(pool), queue, logging.New())
	lambda.Start(func(ctx context.Context, event events.CloudWatchEvent) error { return handler.Handle(ctx, event) })
	return nil
}
