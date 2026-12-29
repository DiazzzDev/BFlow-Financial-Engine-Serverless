package main

import (
	"context"
	"fmt"
	"log"
	"os"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/subscriptions"
)

type renewalQueue struct {
	client *sqs.Client
	url    string
}

func (queue *renewalQueue) Send(ctx context.Context, message subscriptions.ReminderMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode renewal reminder message: %w", err)
	}
	_, err = queue.client.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(queue.url), MessageBody: aws.String(string(body)), MessageGroupId: aws.String(message.UserID), MessageDeduplicationId: aws.String(message.IdempotencyKey)})
	if err != nil {
		return fmt.Errorf("send renewal reminder to SQS: %w", err)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx := context.Background()
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load subscriptions job database URL: %w", err)
	}
	queueURL := secretsEnv("RENEWAL_REMINDERS_QUEUE_URL")
	if queueURL == "" {
		return fmt.Errorf("RENEWAL_REMINDERS_QUEUE_URL is required")
	}
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(cfg), dsn)
	if err != nil {
		return fmt.Errorf("resolve subscriptions job database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open subscriptions job database: %w", err)
	}
	defer pool.Close()
	handler := subscriptions.NewJobHandler(subscriptions.NewJobsRepository(pool), &renewalQueue{client: sqs.NewFromConfig(cfg), url: queueURL}, joblock.New(pool), logging.New())
	lambda.Start(func(ctx context.Context, event events.CloudWatchEvent) error { return handler.Handle(ctx, event) })
	return nil
}

func secretsEnv(name string) string { return os.Getenv(name) }
