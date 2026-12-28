package main

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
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
	ctx := context.Background()
	dsn, err := secrets.Value(ctx, "DATABASE_URL", "DATABASE_URL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load write database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve write database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open write database: %w", err)
	}
	defer pool.Close()
	fromValue, err := secrets.Value(ctx, "AWS_SES_FROM_EMAIL", "AWS_SES_FROM_EMAIL_PARAMETER_NAME")
	if err != nil {
		return fmt.Errorf("load wallet invitation SES sender: %w", err)
	}
	from, err := secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), fromValue)
	if err != nil {
		return fmt.Errorf("resolve wallet invitation SES sender: %w", err)
	}
	repository := wallets.NewWriteRepository(pool, pool)
	mailer := effects.NewAWSWalletInvitationMailer(effects.NewSESAdapter(sesv2.NewFromConfig(awsConfig), from))
	handler := wallets.NewWriteHandler(wallets.NewWriteService(repository, mailer), logging.New())
	lambda.Start(handler.Handle)
	return nil
}
