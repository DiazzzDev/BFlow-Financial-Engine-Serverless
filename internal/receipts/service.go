package receipts

import (
	"context"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

var receiptAmountPattern = regexp.MustCompile(`^[+-]?[0-9]{1,13}(?:\.[0-9]{1,2})?$`)

// Service is the public type used by this package.
type Service struct {
	repository Repository
	publisher  RequestPublisher
	storage    ObjectCleaner
	creator    TransactionCreator
	uploader   DirectFileUploader
}

// NewService creates the receipt service with its persistence and effect ports.
func NewService(repository Repository, publisher RequestPublisher, storage ObjectCleaner, creator TransactionCreator, uploader DirectFileUploader) *Service {
	return &Service{repository: repository, publisher: publisher, storage: storage, creator: creator, uploader: uploader}
}

// ResolveUser performs the corresponding operation for this package.
func (service *Service) ResolveUser(ctx context.Context, subject string) (string, error) {
	userID, err := service.repository.ResolveActiveUser(ctx, subject)
	if err != nil {
		return "", fmt.Errorf("resolve receipt user: %w", err)
	}
	return userID, nil
}

// Register performs the corresponding operation for this package.
func (service *Service) Register(ctx context.Context, userID string, input RegisterInput) (Response, error) {
	if !validUUID(input.FileID) || input.WalletID != "" && !validUUID(input.WalletID) {
		return Response{}, httpx.NewAPIError(400, "BAD_REQUEST", "File and wallet identifiers must be UUIDs.", nil)
	}
	receipt, err := service.repository.Register(ctx, userID, input)
	if err != nil {
		return Response{}, err
	}
	if err := service.publisher.Publish(ctx, receipt.ID); err != nil {
		slog.ErrorContext(ctx, "receipt registered but OCR request was not queued", "receipt_id", receipt.ID, "error", err)
	}
	return response(receipt), nil
}

// UploadDirect stores a supplied receipt file and registers it for later processing.
func (service *Service) UploadDirect(ctx context.Context, userID string, input DirectUploadInput) (Response, error) {
	if service.uploader == nil {
		return Response{}, fmt.Errorf("direct receipt file uploader is not configured")
	}
	file, err := service.uploader.Upload(ctx, userID, DirectFileInput{OriginalFilename: input.Filename, ContentType: input.ContentType, Content: input.Content})
	if err != nil {
		return Response{}, err
	}
	receipt, err := service.Register(ctx, userID, RegisterInput{FileID: file.ID, WalletID: input.WalletID})
	if err != nil {
		if cleanupErr := service.storage.Delete(ctx, file.ObjectKey); cleanupErr != nil {
			slog.ErrorContext(ctx, "receipt registration failed and direct upload cleanup failed", "file_id", file.ID, "error", cleanupErr)
		}
		return Response{}, err
	}
	return receipt, nil
}

// Get performs the corresponding operation for this package.
func (service *Service) Get(ctx context.Context, userID, receiptID string) (Response, error) {
	receipt, err := service.repository.Get(ctx, userID, receiptID)
	if err != nil {
		return Response{}, err
	}
	return response(receipt), nil
}

// Confirm performs the corresponding operation for this package.
func (service *Service) Confirm(ctx context.Context, userID, receiptID string, input ConfirmInput) (Response, error) {
	if err := validateConfirmation(input); err != nil {
		return Response{}, err
	}
	input, err := normalizeConfirmationDate(input)
	if err != nil {
		return Response{}, err
	}
	updated, err := service.repository.Confirm(ctx, userID, receiptID, func(tx idempotency.Transaction, receipt Receipt) (Confirmation, error) {
		if receipt.Status != StatusExtracted {
			return Confirmation{}, httpx.NewAPIError(409, "CONFLICT", fmt.Sprintf("Receipt cannot be confirmed from status %s.", receipt.Status), nil)
		}
		return service.creator.Create(ctx, tx, userID, receipt, input)
	})
	if err != nil {
		return Response{}, err
	}
	return response(updated), nil
}

// Discard performs the corresponding operation for this package.
func (service *Service) Discard(ctx context.Context, userID, receiptID string) error {
	if !validUUID(receiptID) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Receipt id must be a UUID.", nil)
	}
	return service.repository.Discard(ctx, userID, receiptID, func(key string) error {
		return service.storage.Delete(ctx, key)
	})
}

// RecordAudit performs the corresponding operation for this package.
func (service *Service) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	return service.repository.RecordAudit(ctx, userID, method, path, status)
}

func validateConfirmation(input ConfirmInput) error {
	if input.Type != "EXPENSE" && input.Type != "INCOME" {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Receipt transaction type must be EXPENSE or INCOME.", nil)
	}
	if strings.TrimSpace(input.Title) == "" || len([]rune(input.Title)) > 255 {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Receipt transaction title is required and cannot exceed 255 characters.", nil)
	}
	amountText := input.Amount.String()
	if !receiptAmountPattern.MatchString(amountText) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Receipt amount must have up to 13 integer digits and 2 decimal places.", nil)
	}
	amount, ok := new(big.Rat).SetString(amountText)
	if !ok || amount.Sign() == 0 {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Receipt amount must be non-zero.", nil)
	}
	if input.CategoryID != nil && strings.TrimSpace(*input.CategoryID) != "" && !validUUID(*input.CategoryID) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Category id must be a UUID.", nil)
	}
	return nil
}

func normalizeConfirmationDate(input ConfirmInput) (ConfirmInput, error) {
	if input.CategoryID != nil && strings.TrimSpace(*input.CategoryID) == "" {
		input.CategoryID = nil
	}
	if input.Date == nil || strings.TrimSpace(*input.Date) == "" {
		location, err := timex.LoadBusinessLocation()
		if err != nil {
			return ConfirmInput{}, fmt.Errorf("load receipt business timezone: %w", err)
		}
		value := time.Now().In(location).Format(time.DateOnly)
		input.Date = &value
	}
	date, err := time.Parse(time.DateOnly, *input.Date)
	if err != nil {
		return ConfirmInput{}, httpx.NewAPIError(400, "BAD_REQUEST", "Receipt date must use ISO-8601 format.", err)
	}
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return ConfirmInput{}, fmt.Errorf("load receipt business timezone: %w", err)
	}
	today := time.Now().In(location)
	dateText := date.Format(time.DateOnly)
	if dateText < today.AddDate(-50, 0, 0).Format(time.DateOnly) || dateText > today.Format(time.DateOnly) {
		return ConfirmInput{}, httpx.NewAPIError(400, "INVALID_TRANSACTION_DATE", "Receipt date must be within the previous 50 years and not in the future.", nil)
	}
	input.Date = &dateText
	return input, nil
}
