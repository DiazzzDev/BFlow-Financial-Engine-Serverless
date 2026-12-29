package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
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
		return fmt.Errorf("load renewal worker database URL: %w", err)
	}
	accessToken, err := secrets.Value(ctx, "POLAR_ACCESS_TOKEN", "POLAR_ACCESS_TOKEN_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load Polar API access token: %w", err)
	}
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	parameterStore := ssm.NewFromConfig(cfg)
	dsn, err = secrets.Resolve(ctx, parameterStore, dsn)
	if err != nil {
		return fmt.Errorf("resolve renewal worker database URL: %w", err)
	}
	accessToken, err = secrets.Resolve(ctx, parameterStore, accessToken)
	if err != nil {
		return fmt.Errorf("resolve Polar API access token: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open renewal worker database: %w", err)
	}
	defer pool.Close()
	settings := effects.EmailSettings{FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL")}
	dispatcher, mailer, err := effects.NewAWSNotificationDispatcher(ctx, cfg, subscriptions.NewReminderNotificationStore(pool, pool), settings)
	if err != nil {
		return fmt.Errorf("configure reminder notifications: %w", err)
	}
	provider := subscriptions.NewPolarProvider(polarclient.New(os.Getenv("POLAR_ENVIRONMENT"), accessToken, nil), os.Getenv("POLAR_PRODUCT_ID_PRO_MONTHLY"), os.Getenv("POLAR_PRODUCT_ID_PRO_YEARLY"), os.Getenv("POLAR_APP_BASE_URL"))
	worker := subscriptions.NewReminderWorker(subscriptions.NewReminderWorkerRepository(pool), provider, mailer, dispatcher, logging.New())
	lambda.Start(func(ctx context.Context, event events.SQSEvent) error { return worker.Handle(ctx, event) })
	return nil
}
