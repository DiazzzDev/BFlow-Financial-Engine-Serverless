package gmail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// OCRResultProcessor creates Gmail transactions from Textract completions.
type OCRResultProcessor struct {
	repository Repository
	database   pg.Beginner
	writer     TransactionWriter
	textract   ExpenseAnalyzer
	storage    ObjectStore
	notifier   effects.Notifier
	logger     *slog.Logger
	now        func() time.Time
}

// OCRResultDependencies supplies persistence and external effects to the processor.
type OCRResultDependencies struct {
	Database pg.Beginner
	Writer   TransactionWriter
	Textract ExpenseAnalyzer
	Storage  ObjectStore
	Notifier effects.Notifier
	Logger   *slog.Logger
}

// NewOCRResultProcessor routes Textract completions for Gmail imports to the existing transaction writer.
func NewOCRResultProcessor(repository Repository, dependencies OCRResultDependencies) *OCRResultProcessor {
	if dependencies.Logger == nil {
		dependencies.Logger = slog.Default()
	}
	return &OCRResultProcessor{repository: repository, database: dependencies.Database, writer: dependencies.Writer,
		textract: dependencies.Textract, storage: dependencies.Storage, notifier: dependencies.Notifier,
		logger: dependencies.Logger, now: time.Now}
}

// ProcessCompletion handles Textract results for Gmail imports and reports ownership.
func (processor *OCRResultProcessor) ProcessCompletion(ctx context.Context, jobID, status string) (bool, error) {
	message, found, err := processor.repository.ImportByTextractJob(ctx, jobID)
	if err != nil || !found {
		return found, err
	}
	if message.Status != "PROCESSING" {
		return true, processor.cleanupStagedObject(ctx, message)
	}
	if status == "FAILED" {
		return true, processor.failAndCleanup(ctx, message, "TEXTRACT_FAILED")
	}
	if status != "SUCCEEDED" && status != "PARTIAL_SUCCESS" {
		return true, fmt.Errorf("unexpected Gmail Textract status %q", status)
	}
	return true, processor.processSuccessfulCompletion(ctx, jobID, message)
}

func (processor *OCRResultProcessor) failAndCleanup(ctx context.Context, message ImportMessage, errorCode string) error {
	if err := processor.repository.MarkImportFailed(ctx, message.ImportID, errorCode); err != nil {
		return err
	}
	return processor.cleanupStagedObject(ctx, message)
}

func (processor *OCRResultProcessor) processSuccessfulCompletion(ctx context.Context, jobID string, message ImportMessage) error {
	if processor.textract == nil {
		return errors.New("gmail Textract result client is not configured")
	}
	fields, err := processor.textract.GetExpenseAnalysis(ctx, jobID)
	if err != nil {
		return fmt.Errorf("get Gmail Textract results: %w", err)
	}
	parsed := parsedExpenseFields(fields, processor.now())
	if parsed == nil {
		return processor.failAndCleanup(ctx, message, "NO_RECEIPT_TOTAL")
	}
	worker := &ImportWorker{repository: processor.repository, database: processor.database, writer: processor.writer,
		notifier: processor.notifier, logger: processor.logger, now: processor.now}
	if err := worker.createTransaction(ctx, message, message.User, *parsed); err != nil {
		return err
	}
	return processor.cleanupStagedObject(ctx, message)
}

func (processor *OCRResultProcessor) cleanupStagedObject(ctx context.Context, message ImportMessage) error {
	if message.S3ObjectKey == "" || processor.storage == nil {
		return nil
	}
	if err := processor.storage.Delete(ctx, message.S3ObjectKey); err != nil {
		return fmt.Errorf("delete staged Gmail attachment: %w", err)
	}
	return nil
}

var receiptAmountPattern = regexp.MustCompile(`(?i)(?:USD|US\$|\$)?\s*([0-9][0-9.,]{0,16})`)

type receiptFields struct {
	title, amount string
	date          *string
}

func parsedExpenseFields(fields []ExpenseField, now time.Time) *ParsedEmailTransaction {
	var extracted receiptFields
	for _, field := range fields {
		applyExpenseField(&extracted, field)
	}
	return finishExpenseFields(extracted, now)
}

func applyExpenseField(extracted *receiptFields, field ExpenseField) {
	if field.Value == nil {
		return
	}
	value := strings.TrimSpace(*field.Value)
	switch field.Type {
	case "TOTAL":
		if match := receiptAmountPattern.FindStringSubmatch(value); len(match) == 2 {
			extracted.amount = normalizeAmount(match[1])
		}
	case "VENDOR_NAME":
		if extracted.title == "" {
			extracted.title = sanitizeTitle(value)
		}
	case "INVOICE_RECEIPT_DATE":
		if extracted.date == nil {
			extracted.date = parseReceiptDate(value)
		}
	}
}

func finishExpenseFields(extracted receiptFields, now time.Time) *ParsedEmailTransaction {
	if extracted.amount == "" {
		return nil
	}
	if extracted.title == "" {
		extracted.title = "Movimiento desde Gmail"
	}
	if len([]rune(extracted.title)) > 50 {
		extracted.title = string([]rune(extracted.title)[:50])
	}
	if extracted.date == nil {
		if location, err := timex.LoadBusinessLocation(); err == nil {
			value := now.In(location).Format(time.DateOnly)
			extracted.date = &value
		} else {
			value := now.UTC().Format(time.DateOnly)
			extracted.date = &value
		}
	}
	return &ParsedEmailTransaction{Type: "EXPENSE", Title: extracted.title, Amount: extracted.amount, Date: extracted.date}
}

func parseReceiptDate(value string) *string {
	for _, layout := range []string{time.DateOnly, "1/2/2006", "02/01/2006", "2/1/2006", "2006/01/02"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			result := parsed.Format(time.DateOnly)
			return &result
		}
	}
	return nil
}
