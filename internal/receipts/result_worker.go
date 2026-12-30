package receipts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

// Complete performs the corresponding operation for this package.
//
//nolint:gocyclo // OCR completion preserves the existing notification, transaction, and retry sequence.
func (service *OCRService) Complete(ctx context.Context, notification textractNotification) error {
	if notification.API != "StartExpenseAnalysis" {
		return fmt.Errorf("unexpected Textract API %q", notification.API)
	}
	receipt, err := service.repository.FindByTextractJob(ctx, notification.JobID)
	if errors.Is(err, ErrReceiptNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load receipt by Textract job: %w", err)
	}
	if receipt.Status != StatusProcessing {
		return nil
	}
	if notification.Status == "FAILED" {
		if err := service.repository.MarkFailed(ctx, receipt.ID, "Textract could not process this document"); err != nil {
			return fmt.Errorf("save failed receipt status: %w", err)
		}
		return nil
	}
	if notification.Status != "SUCCEEDED" && notification.Status != "PARTIAL_SUCCESS" {
		return fmt.Errorf("unexpected Textract job status %q", notification.Status)
	}
	fields, err := service.textract.GetExpenseAnalysis(ctx, notification.JobID)
	if err != nil {
		return fmt.Errorf("get Textract expense analysis: %w", err)
	}
	if !hasReceiptSignals(fields) {
		if err := service.repository.MarkFailed(ctx, receipt.ID, "No receipt fields detected"); err != nil {
			return fmt.Errorf("save no-fields receipt status: %w", err)
		}
		return nil
	}
	extraction, err := mapFields(fields)
	if err != nil {
		return err
	}
	if err := service.repository.MarkExtracted(ctx, receipt.ID, extraction); err != nil {
		return fmt.Errorf("save OCR extraction: %w", err)
	}
	return nil
}

// HandleResults performs the corresponding operation for this package.
func (worker *OCRService) HandleResults(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: make([]events.SQSBatchItemFailure, 0)}
	for _, message := range event.Records {
		if err := worker.processMessage(ctx, message.Body); err != nil {
			slog.ErrorContext(ctx, "receipt OCR result failed", "message_id", message.MessageId, "error", err)
			response.BatchItemFailures = append(response.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: message.MessageId})
		}
	}
	return response, nil
}

func (worker *OCRService) processMessage(ctx context.Context, body string) error {
	var envelope snsEnvelope
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		slog.WarnContext(ctx, "discarding malformed SNS OCR message", "error", err)
		return nil
	}
	if envelope.Type != "Notification" || strings.TrimSpace(envelope.Message) == "" {
		return nil
	}
	var notification textractNotification
	if err := json.Unmarshal([]byte(envelope.Message), &notification); err != nil {
		slog.WarnContext(ctx, "discarding malformed Textract notification", "error", err)
		return nil
	}
	if notification.JobID == "" || notification.Status == "" {
		slog.WarnContext(ctx, "discarding incomplete Textract notification")
		return nil
	}
	return worker.Complete(ctx, notification)
}

func hasReceiptSignals(fields []ExpenseField) bool {
	for _, field := range fields {
		switch field.Type {
		case "VENDOR_NAME", "TOTAL", "INVOICE_RECEIPT_DATE", "SUBTOTAL", "TAX", "RECEIPT_ID":
			return true
		}
	}
	return false
}
