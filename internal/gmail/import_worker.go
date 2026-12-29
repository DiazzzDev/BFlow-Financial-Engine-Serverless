package gmail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
)

const (
	importClaimTimeout = 10 * time.Minute
	maxGmailAttachment = 10 << 20
)

// ImportWorker processes Gmail SQS imports and writes transactions through the shared service.
type ImportWorker struct {
	repository Repository
	oauth      *OAuthClient
	google     GoogleAPI
	database   pg.Beginner
	writer     TransactionWriter
	storage    ObjectStore
	textract   ExpenseAnalyzer
	notifier   effects.Notifier
	logger     *slog.Logger
	now        func() time.Time
}

// ImportWorkerDependencies supplies persistence and provider ports to ImportWorker.
type ImportWorkerDependencies struct {
	OAuth    *OAuthClient
	Google   GoogleAPI
	Database pg.Beginner
	Writer   TransactionWriter
	Storage  ObjectStore
	Textract ExpenseAnalyzer
	Notifier effects.Notifier
	Logger   *slog.Logger
}

// NewImportWorker consumes Gmail SQS messages and records transactions through the shared write service.
func NewImportWorker(repository Repository, dependencies ImportWorkerDependencies) *ImportWorker {
	if dependencies.Logger == nil {
		dependencies.Logger = slog.Default()
	}
	return &ImportWorker{repository: repository, oauth: dependencies.OAuth, google: dependencies.Google, database: dependencies.Database,
		writer: dependencies.Writer, storage: dependencies.Storage, textract: dependencies.Textract,
		notifier: dependencies.Notifier, logger: dependencies.Logger, now: time.Now}
}

// Handle processes an SQS batch and reports records that should be retried.
func (worker *ImportWorker) Handle(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: make([]events.SQSBatchItemFailure, 0)}
	for _, record := range event.Records {
		if err := worker.processRecord(ctx, record.Body); err != nil {
			worker.logger.ErrorContext(ctx, "gmail import message failed", "import_message_id", record.MessageId, "error_type", fmt.Sprintf("%T", err))
			response.BatchItemFailures = append(response.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: record.MessageId})
		}
	}
	return response, nil
}

func (worker *ImportWorker) processRecord(ctx context.Context, body string) error {
	incoming, err := decodeImportMessage(body)
	if err != nil {
		return err
	}
	message, integration, user, found, err := worker.claimImportMessage(ctx, incoming)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	return worker.processClaimedImport(ctx, message, integration, user)
}

func decodeImportMessage(body string) (ImportMessage, error) {
	var incoming ImportMessage
	if err := json.Unmarshal([]byte(body), &incoming); err != nil {
		return ImportMessage{}, fmt.Errorf("decode Gmail import message: %w", err)
	}
	if incoming.ImportID == "" || incoming.UserID == "" || incoming.WalletID == "" || incoming.IntegrationID == "" ||
		incoming.MessageID == "" || incoming.AttachmentID == "" || incoming.MIMEType == "" {
		return ImportMessage{}, errors.New("gmail import message is incomplete")
	}
	return incoming, nil
}

func (worker *ImportWorker) claimImportMessage(ctx context.Context, incoming ImportMessage) (ImportMessage, Integration, User, bool, error) {
	message, integration, user, found, err := worker.repository.ImportMessage(ctx, incoming)
	if err != nil {
		return ImportMessage{}, Integration{}, User{}, false, err
	}
	if !found {
		worker.logger.InfoContext(ctx, "stale Gmail import message ignored", "import_id", incoming.ImportID)
		return ImportMessage{}, Integration{}, User{}, false, nil
	}
	now := worker.now()
	claimed, err := worker.repository.ClaimImport(ctx, message.ImportID, now, now.Add(-importClaimTimeout))
	if err != nil {
		return ImportMessage{}, Integration{}, User{}, false, err
	}
	if !claimed {
		worker.logger.InfoContext(ctx, "duplicate Gmail import message ignored", "import_id", message.ImportID)
		return ImportMessage{}, Integration{}, User{}, false, nil
	}
	return message, integration, user, true, nil
}

func (worker *ImportWorker) processClaimedImport(ctx context.Context, message ImportMessage, integration Integration, user User) error {
	if integration.Status != "CONNECTED" {
		return worker.fail(ctx, message.ImportID, "GMAIL_DISCONNECTED", nil)
	}

	accessToken, err := worker.oauth.AccessToken(ctx, integration)
	if err != nil {
		return worker.fail(ctx, message.ImportID, "AUTHORIZATION_INVALID", err)
	}
	content, err := worker.google.DownloadAttachment(ctx, accessToken, message.MessageID, message.AttachmentID)
	if err != nil {
		return fmt.Errorf("download Gmail message content: %w", err)
	}
	defer clear(content)

	return worker.processDownloadedContent(ctx, message, user, content)
}

func (worker *ImportWorker) processDownloadedContent(ctx context.Context, message ImportMessage, user User, content []byte) error {
	if strings.EqualFold(message.MIMEType, "text/plain") || strings.EqualFold(message.MIMEType, "text/html") {
		parsed := ParseEmailTransaction(string(content))
		if parsed == nil {
			return worker.fail(ctx, message.ImportID, "NO_TRANSACTION_DETAILS", nil)
		}
		return worker.createTransaction(ctx, message, user, *parsed)
	}

	return worker.startAttachmentAnalysis(ctx, message, content)
}

func (worker *ImportWorker) startAttachmentAnalysis(ctx context.Context, message ImportMessage, content []byte) error {
	if len(content) == 0 || len(content) > maxGmailAttachment {
		return worker.fail(ctx, message.ImportID, "ATTACHMENT_SIZE_INVALID", nil)
	}
	extension, ok := validateAttachment(message.MIMEType, content)
	if !ok {
		return worker.fail(ctx, message.ImportID, "ATTACHMENT_CONTENT_INVALID", nil)
	}
	if worker.storage == nil || worker.textract == nil {
		return errors.New("gmail attachment processing is not configured")
	}
	key := path.Join("tmp", "gmail", message.ImportID, "source"+extension)
	if err := worker.storage.Put(ctx, key, content, message.MIMEType); err != nil {
		return fmt.Errorf("stage Gmail attachment: %w", err)
	}
	jobID, err := worker.textract.StartExpenseAnalysis(ctx, key, message.ImportID)
	if err != nil {
		return worker.removeStagedObject(ctx, key, fmt.Errorf("start Gmail attachment analysis: %w", err))
	}
	if err := worker.repository.MarkImportProcessing(ctx, message.ImportID, key, jobID); err != nil {
		return worker.removeStagedObject(ctx, key, fmt.Errorf("record Gmail attachment analysis: %w", err))
	}
	worker.logger.InfoContext(ctx, "Gmail attachment sent for analysis", "import_id", message.ImportID, "textract_job_id", jobID)
	return nil
}

func (worker *ImportWorker) removeStagedObject(ctx context.Context, key string, cause error) error {
	if err := worker.storage.Delete(ctx, key); err != nil {
		return errors.Join(cause, fmt.Errorf("delete staged Gmail attachment after failed submission: %w", err))
	}
	return cause
}

func validateAttachment(mimeType string, content []byte) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/pdf":
		if len(content) >= 5 && string(content[:5]) == "%PDF-" {
			return ".pdf", true
		}
	case "image/jpeg":
		if len(content) >= 3 && content[0] == 0xff && content[1] == 0xd8 && content[2] == 0xff {
			return ".jpg", true
		}
	case "image/png":
		if len(content) >= 8 && string(content[:8]) == "\x89PNG\r\n\x1a\n" {
			return ".png", true
		}
	}
	return "", false
}

func (worker *ImportWorker) fail(ctx context.Context, importID, code string, cause error) error {
	if err := worker.repository.MarkImportFailed(ctx, importID, code); err != nil {
		if cause != nil {
			return errors.Join(cause, fmt.Errorf("mark Gmail import failed: %w", err))
		}
		return fmt.Errorf("mark Gmail import failed: %w", err)
	}
	if cause != nil {
		worker.logger.WarnContext(ctx, "Gmail import marked failed", "import_id", importID, "error_type", fmt.Sprintf("%T", cause))
	}
	return nil
}
