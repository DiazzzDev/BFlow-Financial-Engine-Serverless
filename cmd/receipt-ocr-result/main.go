package main

import (
	"context"
	"fmt"
	"log"
	"os"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/diazzzdev/bflow-serverless/internal/adapters/gmailtransaction"
	"github.com/diazzzdev/bflow-serverless/internal/gmail"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
	"github.com/diazzzdev/bflow-serverless/internal/receiptapp"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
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
		return fmt.Errorf("load OCR database URL: %w", err)
	}
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS configuration: %w", err)
	}
	dsn, err = secrets.Resolve(ctx, ssm.NewFromConfig(awsConfig), dsn)
	if err != nil {
		return fmt.Errorf("resolve OCR database URL: %w", err)
	}
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open OCR database: %w", err)
	}
	defer pool.Close()
	bucket := os.Getenv("RECEIPT_STORAGE_BUCKET")
	adapter := effects.NewTextractAdapter(textract.NewFromConfig(awsConfig), bucket, os.Getenv("RECEIPT_OCR_RESULTS_TOPIC_ARN"), os.Getenv("TEXTRACT_NOTIFICATION_ROLE_ARN"))
	service := receipts.NewOCRService(receipts.NewRepository(pool, pool), receiptapp.Textract(adapter))
	gmailRepository := gmail.NewRepository(pool)
	notifier, _, err := effects.NewAWSNotificationDispatcher(ctx, awsConfig, gmailtransaction.NewNotificationStore(pool), effects.EmailSettings{
		FrontendURL: os.Getenv("APP_FRONTEND_URL"), LogoURL: os.Getenv("APP_EMAIL_LOGO_URL"), SupportEmail: os.Getenv("SUPPORT_EMAIL"),
	})
	if err != nil {
		return fmt.Errorf("configure OCR result notifications: %w", err)
	}
	gmailResults := gmail.NewOCRResultProcessor(gmailRepository, gmail.OCRResultDependencies{
		Database: pool, Writer: gmailtransaction.NewWriter(pool, pool), Textract: gmail.NewExpenseAnalyzer(adapter),
		Storage: effects.NewS3ObjectStorage(s3.NewFromConfig(awsConfig), bucket), Notifier: notifier, Logger: logging.New(),
	})
	lambda.Start(func(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
		return handleResults(ctx, event, service, gmailResults)
	})
	return nil
}

func handleResults(ctx context.Context, event events.SQSEvent, receiptsService *receipts.OCRService, gmailResults *gmail.OCRResultProcessor) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: make([]events.SQSBatchItemFailure, 0)}
	receiptRecords := make([]events.SQSMessage, 0, len(event.Records))
	for _, record := range event.Records {
		var envelope struct {
			Type    string `json:"Type"`
			Message string `json:"Message"`
		}
		var notification struct {
			JobID  string `json:"JobId"`
			Status string `json:"Status"`
			API    string `json:"API"`
		}
		if json.Unmarshal([]byte(record.Body), &envelope) == nil && envelope.Type == "Notification" &&
			json.Unmarshal([]byte(envelope.Message), &notification) == nil && notification.API == "StartExpenseAnalysis" && notification.JobID != "" {
			handled, err := gmailResults.ProcessCompletion(ctx, notification.JobID, notification.Status)
			if handled {
				if err != nil {
					response.BatchItemFailures = append(response.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: record.MessageId})
				}
				continue
			}
		}
		receiptRecords = append(receiptRecords, record)
	}
	if len(receiptRecords) > 0 {
		receiptResponse, err := receiptsService.HandleResults(ctx, events.SQSEvent{Records: receiptRecords})
		if err != nil {
			return events.SQSEventResponse{}, err
		}
		response.BatchItemFailures = append(response.BatchItemFailures, receiptResponse.BatchItemFailures...)
	}
	return response, nil
}
