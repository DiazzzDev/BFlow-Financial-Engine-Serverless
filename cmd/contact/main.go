package main

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/diazzzdev/bflow-serverless/internal/contact"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	mailer, err := effects.NewAWSContactMailer(ctx, awsConfig)
	if err != nil {
		return fmt.Errorf("configure contact email: %w", err)
	}
	lambda.Start(contact.NewHandler(mailer, logging.New()).Handle)
	return nil
}
