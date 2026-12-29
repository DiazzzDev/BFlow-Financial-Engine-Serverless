package gmail

import (
	"context"
	"errors"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

var (
	// ErrConnectionRequired indicates that a user must connect Gmail before syncing.
	ErrConnectionRequired = errors.New("gmail connection is required")
	// ErrAuthorizationInvalid indicates the stored Gmail authorization cannot be used.
	ErrAuthorizationInvalid = errors.New("gmail authorization is invalid or revoked")
	// ErrNoOAuthState indicates that an OAuth callback has no matching state.
	ErrNoOAuthState = errors.New("gmail oauth state is invalid")
	// ErrImportStateChanged indicates another worker changed an import concurrently.
	ErrImportStateChanged = errors.New("gmail import state changed during processing")
	// ErrAutoSyncStateChanged indicates another worker changed an auto-sync claim.
	ErrAutoSyncStateChanged = errors.New("gmail auto-sync state changed during processing")
)

// Status describes whether a user's Gmail integration is connected.
type Status struct {
	Connected bool   `json:"connected"`
	Status    string `json:"status"`
}

// SyncRequest contains the limits and wallet selection for a Gmail sync.
type SyncRequest struct {
	WalletID     string `json:"walletId"`
	LookbackDays int    `json:"lookbackDays"`
	MaxMessages  int    `json:"maxMessages"`
	DryRun       bool   `json:"dryRun"`
}

// SyncResponse summarizes discovered Gmail messages and queued imports.
type SyncResponse struct {
	MessagesFound         int `json:"messagesFound"`
	CompatibleAttachments int `json:"compatibleAttachments"`
	Duplicates            int `json:"duplicates"`
	QueuedForProcessing   int `json:"queuedForProcessing"`
	PartialErrors         int `json:"partialErrors"`
}

// Import is the public status of one Gmail message import.
type Import struct {
	ID              string    `json:"id"`
	Status          string    `json:"status"`
	TransactionID   *string   `json:"transactionId"`
	ExpenseID       *string   `json:"expenseId"`
	TransactionType *string   `json:"transactionType"`
	ErrorCode       *string   `json:"errorCode"`
	CreatedAt       time.Time `json:"createdAt"`
}

// Integration stores the Gmail authorization and wallet association.
type Integration struct {
	ID                    string
	UserID                string
	WalletID              *string
	EncryptedRefreshToken string
	Status                string
}

// User contains the owner details needed to process a Gmail import.
type User struct {
	ID, Email, Name, Language string
}

// ConnectedAccount is an eligible user, wallet, and Gmail integration tuple.
type ConnectedAccount struct {
	UserID, WalletID, IntegrationID string
}

// AutoSyncMessage identifies one user's idempotent Gmail auto-sync job.
type AutoSyncMessage struct {
	JobName        string `json:"jobName"`
	UserID         string `json:"userId"`
	WalletID       string `json:"walletId"`
	IntegrationID  string `json:"integrationId"`
	LogicalRunID   string `json:"logicalRunId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// ImportMessage identifies one Gmail message or attachment queued for import.
type ImportMessage struct {
	ImportID      string `json:"importId"`
	UserID        string `json:"userId"`
	WalletID      string `json:"walletId"`
	IntegrationID string `json:"integrationId"`
	MessageID     string `json:"messageId"`
	AttachmentID  string `json:"attachmentId"`
	MIMEType      string `json:"mimeType"`
	S3ObjectKey   string `json:"-"`
	Status        string `json:"-"`
	User          User   `json:"-"`
}

// TextPart contains one bounded text part from a Gmail message.
type TextPart struct {
	PartID, MIMEType, Preview string
	Size                      int
}

// Attachment describes a Gmail attachment eligible for import processing.
type Attachment struct {
	ID, MIMEType string
	Size         int64
}

// OAuthRepository persists Gmail OAuth state and integration records.
type OAuthRepository interface {
	CreateOAuthState(context.Context, string, string, time.Time) error
	ConsumeOAuthState(context.Context, string, time.Time) (User, bool, error)
	DefaultWallet(context.Context, string) (string, bool, error)
	UpsertIntegration(context.Context, string, string, *string) error
	UpdateIntegrationStatus(context.Context, string, string) error
}

// Repository provides Gmail integration, sync, and import persistence.
type Repository interface {
	OAuthRepository
	Status(context.Context, string) (Status, error)
	Integration(context.Context, string, string) (Integration, bool, error)
	DeleteIntegration(context.Context, string) error
	Imports(context.Context, string) ([]Import, error)
	RequireWallet(context.Context, string, string) error
	SetIntegrationWallet(context.Context, string, string) error
	ResolveUser(context.Context, string) (string, error)
	FindConnectedAccounts(context.Context) ([]ConnectedAccount, error)
	QueueAutoSync(context.Context, ConnectedAccount, string) (AutoSyncMessage, bool, error)
	ClaimAutoSync(context.Context, string, time.Time, time.Time) (bool, error)
	CompleteAutoSync(context.Context, string) error
	DeleteExpiredOAuthStates(context.Context, time.Time) (int64, error)
	HasMessageImport(context.Context, string, string) (bool, error)
	CreateImport(context.Context, ImportMessage) (string, bool, error)
	DeleteImport(context.Context, string) error
	ImportMessage(context.Context, ImportMessage) (ImportMessage, Integration, User, bool, error)
	ClaimImport(context.Context, string, time.Time, time.Time) (bool, error)
	MarkImportProcessing(context.Context, string, string, string) error
	MarkImportFailed(context.Context, string, string) error
	MarkImportCompleted(context.Context, string, string, string) error
	MarkImportCompletedInTransaction(context.Context, idempotency.Transaction, string, string, string) error
	ImportByTextractJob(context.Context, string) (ImportMessage, bool, error)
}

// MessageQueue queues Gmail message imports for asynchronous processing.
type MessageQueue interface {
	Send(context.Context, ImportMessage) error
}

// AutoSyncQueue queues per-user Gmail automatic synchronization jobs.
type AutoSyncQueue interface {
	SendAutoSync(context.Context, AutoSyncMessage) error
}

// GoogleAPI provides the Gmail message operations used by sync and import workers.
type GoogleAPI interface {
	ListMessageIDs(context.Context, string, int, int) ([]string, error)
	ListAttachments(context.Context, string, string) ([]Attachment, error)
	ListTextParts(context.Context, string, string) ([]TextPart, error)
	DownloadAttachment(context.Context, string, string, string) ([]byte, error)
}

// TokenCipher encrypts and decrypts Gmail refresh tokens.
type TokenCipher interface {
	Encrypt(context.Context, string) (string, error)
	Decrypt(context.Context, string) (string, error)
}

// OCRCompletionHandler handles one Textract completion for Gmail imports.
type OCRCompletionHandler interface {
	ProcessCompletion(context.Context, string, string) (bool, error)
}

// ObjectStore stores and removes temporary Gmail import objects.
type ObjectStore interface {
	Put(context.Context, string, []byte, string) error
	Delete(context.Context, string) error
}

// ExpenseField is one normalized field returned by receipt analysis.
type ExpenseField struct {
	Type       string
	Value      *string
	Confidence *float64
}

// ExpenseAnalyzer submits documents to Textract and reads their extracted fields.
type ExpenseAnalyzer interface {
	StartExpenseAnalysis(context.Context, string, string) (string, error)
	GetExpenseAnalysis(context.Context, string) ([]ExpenseField, error)
}

// FinancialTransactionInput is the data passed to the existing write service.
type FinancialTransactionInput struct {
	Title       string
	Description *string
	Amount      string
	Date        string
	WalletID    string
	CategoryID  *string
	Source      string
	Language    string
}

// FinancialTransaction is the identifier returned by the existing write service.
type FinancialTransaction struct{ ID string }

// TransactionWriter creates a transaction through the existing financial write service.
type TransactionWriter interface {
	Create(context.Context, idempotency.Transaction, string, FinancialTransactionInput, string) (FinancialTransaction, error)
}
