package receipts

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

const workerReceiptID = "00000000-0000-4000-8000-000000000123"

func TestOCRRequestWorkerSkipsInvalidAndAlreadyProcessingReceipts(t *testing.T) {
	repository := &ocrWorkerRepository{receipt: Receipt{ID: workerReceiptID, ObjectKey: "users/receipt.pdf", Status: StatusReceived}}
	textract := &ocrWorkerTextract{jobID: "textract-job-1"}
	worker := NewOCRService(repository, textract)
	event := events.SQSEvent{Records: []events.SQSMessage{
		{MessageId: "invalid", Body: "not-a-uuid"},
		{MessageId: "valid", Body: workerReceiptID},
	}}

	response, err := worker.HandleRequests(context.Background(), event)
	if err != nil || len(response.BatchItemFailures) != 0 {
		t.Fatalf("HandleRequests() = (%+v, %v), want no retry failures", response, err)
	}
	if textract.startCalls != 1 || repository.receipt.Status != StatusProcessing || repository.receipt.TextractJobID != "textract-job-1" {
		t.Fatalf("request state: starts=%d receipt=%+v", textract.startCalls, repository.receipt)
	}

	response, err = worker.HandleRequests(context.Background(), events.SQSEvent{Records: []events.SQSMessage{
		{MessageId: "duplicate", Body: workerReceiptID},
	}})
	if err != nil || len(response.BatchItemFailures) != 0 || textract.startCalls != 1 {
		t.Fatalf("duplicate HandleRequests() = (%+v, %v), starts=%d", response, err, textract.startCalls)
	}
}

func TestOCRRequestWorkerReturnsRetryableItemFailure(t *testing.T) {
	repository := &ocrWorkerRepository{receipt: Receipt{ID: workerReceiptID, Status: StatusReceived}}
	textract := &ocrWorkerTextract{startErr: errors.New("Textract unavailable")}
	worker := NewOCRService(repository, textract)
	response, err := worker.HandleRequests(context.Background(), events.SQSEvent{Records: []events.SQSMessage{
		{MessageId: "retry-me", Body: workerReceiptID},
	}})
	if err != nil || len(response.BatchItemFailures) != 1 || response.BatchItemFailures[0].ItemIdentifier != "retry-me" {
		t.Fatalf("HandleRequests() = (%+v, %v), want retry-me in batch failures", response, err)
	}
	if repository.receipt.Status != StatusReceived {
		t.Fatalf("receipt status = %s, want RECEIVED after Textract start failed", repository.receipt.Status)
	}
}

func TestOCRResultWorkerMarksFailureAndAcknowledgesDuplicateNotification(t *testing.T) {
	repository := &ocrWorkerRepository{receipt: Receipt{ID: workerReceiptID, Status: StatusProcessing, TextractJobID: "textract-job-1"}}
	worker := NewOCRService(repository, &ocrWorkerTextract{})
	message := `{"Type":"Notification","Message":"{\"JobId\":\"textract-job-1\",\"Status\":\"FAILED\",\"API\":\"StartExpenseAnalysis\"}"}`
	event := events.SQSEvent{Records: []events.SQSMessage{{MessageId: "result-1", Body: message}}}
	response, err := worker.HandleResults(context.Background(), event)
	if err != nil || len(response.BatchItemFailures) != 0 || repository.receipt.Status != StatusFailed {
		t.Fatalf("HandleResults() = (%+v, %v), receipt=%+v", response, err, repository.receipt)
	}

	response, err = worker.HandleResults(context.Background(), event)
	if err != nil || len(response.BatchItemFailures) != 0 || repository.markFailedCalls != 1 {
		t.Fatalf("duplicate HandleResults() = (%+v, %v), mark failed calls=%d", response, err, repository.markFailedCalls)
	}
}

func TestOCRResultWorkerRetriesTextractReadFailures(t *testing.T) {
	repository := &ocrWorkerRepository{receipt: Receipt{ID: workerReceiptID, Status: StatusProcessing, TextractJobID: "textract-job-1"}}
	textract := &ocrWorkerTextract{fieldsErr: errors.New("Textract read unavailable")}
	worker := NewOCRService(repository, textract)
	message := `{"Type":"Notification","Message":"{\"JobId\":\"textract-job-1\",\"Status\":\"SUCCEEDED\",\"API\":\"StartExpenseAnalysis\"}"}`
	response, err := worker.HandleResults(context.Background(), events.SQSEvent{Records: []events.SQSMessage{{MessageId: "retry-result", Body: message}}})
	if err != nil || len(response.BatchItemFailures) != 1 || response.BatchItemFailures[0].ItemIdentifier != "retry-result" {
		t.Fatalf("HandleResults() = (%+v, %v), want retry-result in batch failures", response, err)
	}
}

type ocrWorkerRepository struct {
	Repository
	receipt           Receipt
	findErr           error
	markProcessingErr error
	markFailedErr     error
	markFailedCalls   int
}

func (repository *ocrWorkerRepository) FindForRequest(context.Context, string) (Receipt, error) {
	return repository.receipt, repository.findErr
}

func (repository *ocrWorkerRepository) MarkProcessing(_ context.Context, _ string, jobID string) error {
	if repository.markProcessingErr != nil {
		return repository.markProcessingErr
	}
	repository.receipt.Status = StatusProcessing
	repository.receipt.TextractJobID = jobID
	return nil
}

func (repository *ocrWorkerRepository) FindByTextractJob(_ context.Context, jobID string) (Receipt, error) {
	if repository.receipt.TextractJobID != jobID {
		return Receipt{}, ErrReceiptNotFound
	}
	return repository.receipt, nil
}

func (repository *ocrWorkerRepository) MarkExtracted(_ context.Context, _ string, _ Extraction) error {
	repository.receipt.Status = StatusExtracted
	return nil
}

func (repository *ocrWorkerRepository) MarkFailed(_ context.Context, _ string, reason string) error {
	repository.markFailedCalls++
	if repository.markFailedErr != nil {
		return repository.markFailedErr
	}
	repository.receipt.Status = StatusFailed
	repository.receipt.FailureReason = &reason
	return nil
}

type ocrWorkerTextract struct {
	jobID      string
	startErr   error
	fields     []ExpenseField
	fieldsErr  error
	startCalls int
}

func (textract *ocrWorkerTextract) StartExpenseAnalysis(context.Context, string, string) (string, error) {
	textract.startCalls++
	return textract.jobID, textract.startErr
}

func (textract *ocrWorkerTextract) GetExpenseAnalysis(context.Context, string) ([]ExpenseField, error) {
	return textract.fields, textract.fieldsErr
}
