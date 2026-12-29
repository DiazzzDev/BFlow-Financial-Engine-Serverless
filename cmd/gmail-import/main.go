package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/diazzzdev/bflow-serverless/internal/adapters/gmailtransaction"
	"github.com/diazzzdev/bflow-serverless/internal/gmail"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	settings, err := loadImportSettings()
	if err != nil {
		return err
	}
	worker, pool, err := buildImportWorker(ctx, settings)
	if err != nil {
		return err
	}
	defer pool.Close()
	lambda.Start(worker.Handle)
	return nil
}

type importSettings struct {
	secretARN, apiBaseURL, frontendURL string
	bucket, topicARN, roleARN          string
}

func loadImportSettings() (importSettings, error) {
	var settings importSettings
	var err error
	if settings.secretARN, err = requiredEnv("GMAIL_OAUTH_SECRET_ARN"); err != nil {
		return importSettings{}, err
	}
	if settings.apiBaseURL, err = requiredEnv("GMAIL_API_BASE_URL"); err != nil {
		return importSettings{}, err
	}
	if settings.frontendURL, err = requiredEnv("APP_FRONTEND_URL"); err != nil {
		return importSettings{}, err
	}
	if settings.bucket, err = requiredEnv("RECEIPT_STORAGE_BUCKET"); err != nil {
		return importSettings{}, err
	}
	if settings.topicARN, err = requiredEnv("RECEIPT_OCR_RESULTS_TOPIC_ARN"); err != nil {
		return importSettings{}, err
	}
	if settings.roleARN, err = requiredEnv("TEXTRACT_NOTIFICATION_ROLE_ARN"); err != nil {
		return importSettings{}, err
	}
	return settings, nil
}

func buildImportWorker(ctx context.Context, settings importSettings) (*gmail.ImportWorker, *pgxpool.Pool, error) {
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return nil, nil, fmt.Errorf("load Gmail import database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve Gmail import database URL: %w", err)
	}
	clientID, clientSecret, err := gmail.LoadOAuthCredentials(ctx, secretsmanager.NewFromConfig(awsConfig), settings.secretARN)
	if err != nil {
		return nil, nil, fmt.Errorf("load Gmail OAuth configuration: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("open Gmail import database: %w", err)
	}
	repository := gmail.NewRepository(pool)
	oauth := gmail.NewOAuthClient(repository, gmail.NewTokenCipher(kms.NewFromConfig(awsConfig)), gmail.OAuthConfig{
		ClientID: clientID, ClientSecret: clientSecret, APIBaseURL: settings.apiBaseURL, FrontendURL: settings.frontendURL,
	}, nil)
	textractAdapter := effects.NewTextractAdapter(textract.NewFromConfig(awsConfig), settings.bucket, settings.topicARN, settings.roleARN)
	storage := effects.NewS3ObjectStorage(s3.NewFromConfig(awsConfig), settings.bucket)
	writer := gmailtransaction.NewWriter(pool, pool)
	notifier, _, err := effects.NewAWSNotificationDispatcher(ctx, awsConfig, gmailtransaction.NewNotificationStore(pool), effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("configure Gmail import notifications: %w", err)
	}
	worker := gmail.NewImportWorker(repository, gmail.ImportWorkerDependencies{
		OAuth: oauth, Google: gmail.NewGoogleAPIClient(nil, ""), Database: pool, Writer: writer, Storage: storage,
		Textract: gmail.NewExpenseAnalyzer(textractAdapter), Notifier: notifier, Logger: logging.New(),
	})
	return worker, pool, nil
}

func requiredEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}
