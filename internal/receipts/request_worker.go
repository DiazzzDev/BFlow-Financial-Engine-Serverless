package receipts

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"

	"github.com/aws/aws-lambda-go/events"
)

// Start performs the corresponding operation for this package.
func (service *OCRService) Start(ctx context.Context, receiptID string) error {
	receipt, err := service.repository.FindForRequest(ctx, receiptID)
	if err != nil {
		return fmt.Errorf("load receipt for OCR: %w", err)
	}
	if receipt.Status != StatusReceived {
		return nil
	}
	jobID, err := service.textract.StartExpenseAnalysis(ctx, receipt.ObjectKey, receipt.ID)
	if err != nil {
		return fmt.Errorf("start Textract expense analysis: %w", err)
	}
	if err := service.repository.MarkProcessing(ctx, receipt.ID, jobID); err != nil {
		return fmt.Errorf("save Textract job id: %w", err)
	}
	return nil
}

func validUUID(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 || len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
		return false
	}
	_, err := hex.DecodeString(strings.Join(parts, ""))
	return err == nil
}

// HandleRequests performs the corresponding operation for this package.
func (worker *OCRService) HandleRequests(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: make([]events.SQSBatchItemFailure, 0)}
	for _, message := range event.Records {
		receiptID := strings.TrimSpace(message.Body)
		if !validUUID(receiptID) {
			slog.WarnContext(ctx, "discarding invalid receipt OCR request", "message_id", message.MessageId)
			continue
		}
		if err := worker.Start(ctx, receiptID); err != nil {
			slog.ErrorContext(ctx, "receipt OCR request failed", "receipt_id", receiptID, "error", err)
			response.BatchItemFailures = append(response.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: message.MessageId})
		}
	}
	return response, nil
}
