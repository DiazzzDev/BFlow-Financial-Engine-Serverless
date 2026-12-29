package gmail

import (
	"context"
	"errors"
	"testing"
)

type trackingObjectStore struct{ deleted []string }

func (store *trackingObjectStore) Put(context.Context, string, []byte, string) error { return nil }
func (store *trackingObjectStore) Delete(_ context.Context, key string) error {
	store.deleted = append(store.deleted, key)
	return nil
}

type failingExpenseAnalyzer struct{ err error }

func (analyzer failingExpenseAnalyzer) StartExpenseAnalysis(context.Context, string, string) (string, error) {
	return "", analyzer.err
}
func (failingExpenseAnalyzer) GetExpenseAnalysis(context.Context, string) ([]ExpenseField, error) {
	return nil, nil
}

func TestAttachmentStagingIsRemovedWhenTextractSubmissionFails(t *testing.T) {
	storage := &trackingObjectStore{}
	worker := &ImportWorker{storage: storage, textract: failingExpenseAnalyzer{err: errors.New("submit failed")}}
	err := worker.startAttachmentAnalysis(context.Background(), ImportMessage{ImportID: "import", MIMEType: "application/pdf"}, []byte("%PDF-1.7"))
	if err == nil {
		t.Fatal("expected Textract submission error")
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "tmp/gmail/import/source.pdf" {
		t.Fatalf("staged objects deleted = %v", storage.deleted)
	}
}
