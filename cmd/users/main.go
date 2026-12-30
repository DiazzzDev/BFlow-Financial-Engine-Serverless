package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/users"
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
	bucket := os.Getenv("RECEIPT_STORAGE_BUCKET")
	if bucket == "" {
		return fmt.Errorf("RECEIPT_STORAGE_BUCKET is required for user profile pictures")
	}
	avatarLimit, err := avatarMaxFileSize()
	if err != nil {
		return err
	}
	verifier := authn.NewVerifier(awsConfig.Region, os.Getenv("COGNITO_USER_POOL_ID"), strings.Split(os.Getenv("COGNITO_CLIENT_IDS"), ","))
	repository := users.NewPostgresRepository(pool)
	mailer, err := effects.NewAWSAccountDeletionMailer(ctx, awsConfig, effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		return fmt.Errorf("configure account lifecycle mailer: %w", err)
	}
	storage := effects.NewS3ObjectStorage(s3.NewFromConfig(awsConfig), bucket)
	moderator := effects.NewRekognitionModerator(rekognition.NewFromConfig(awsConfig), bucket)
	service := users.NewService(repository, verifier, users.Dependencies{
		Pictures: storage, Moderator: moderator, DeletionMailer: mailer,
		BaseURL: os.Getenv("APP_BASE_URL"), AvatarMaxBytes: avatarLimit,
	})
	lambda.Start(users.NewHandler(service, logging.New()).Handle)
	return nil
}
