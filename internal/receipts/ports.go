package receipts

import (
	"context"
	"errors"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

// ErrReceiptNotFound identifies an error condition reported by this package.
var ErrReceiptNotFound = errors.New("receipt not found")

// Repository is the public type used by this package.
type Repository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	Register(context.Context, string, RegisterInput) (Receipt, error)
	Get(context.Context, string, string) (Receipt, error)
	Confirm(context.Context, string, string, func(idempotency.Transaction, Receipt) (Confirmation, error)) (Receipt, error)
	Discard(context.Context, string, string, func(string) error) error
	RecordAudit(context.Context, string, string, string, int) error
	FindForRequest(context.Context, string) (Receipt, error)
	MarkProcessing(context.Context, string, string) error
	FindByTextractJob(context.Context, string) (Receipt, error)
	MarkExtracted(context.Context, string, Extraction) error
	MarkFailed(context.Context, string, string) error
}

// RequestPublisher is the public type used by this package.
type RequestPublisher interface {
	Publish(context.Context, string) error
}

// ObjectCleaner is the public type used by this package.
type ObjectCleaner interface {
	Delete(context.Context, string) error
}

// TransactionCreator is the public type used by this package.
type TransactionCreator interface {
	Create(context.Context, idempotency.Transaction, string, Receipt, ConfirmInput) (Confirmation, error)
}

// DirectFileInput carries an already-complete file to the storage adapter.
type DirectFileInput struct {
	OriginalFilename string
	ContentType      string
	Content          []byte
}

// UploadedFile contains the persisted metadata returned after a direct upload.
type UploadedFile struct {
	ID        string
	ObjectKey string
}

// DirectFileUploader stores complete receipt files outside the receipt domain.
type DirectFileUploader interface {
	Upload(context.Context, string, DirectFileInput) (UploadedFile, error)
}

// Textract is the public type used by this package.
type Textract interface {
	StartExpenseAnalysis(context.Context, string, string) (string, error)
	GetExpenseAnalysis(context.Context, string) ([]ExpenseField, error)
}

// OCRService is the public type used by this package.
type OCRService struct {
	repository Repository
	textract   Textract
}

// NewOCRService constructs a new OCRService.
func NewOCRService(repository Repository, textract Textract) *OCRService {
	return &OCRService{repository: repository, textract: textract}
}
