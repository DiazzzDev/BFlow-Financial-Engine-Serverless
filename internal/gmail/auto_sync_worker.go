package gmail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

const autoSyncClaimTimeout = 10 * time.Minute

// AutoSyncWorker consumes idempotent per-user Gmail auto-sync messages.
type AutoSyncWorker struct {
	repository Repository
	service    *Service
	logger     *slog.Logger
	now        func() time.Time
}

// NewAutoSyncWorker creates a worker for the Gmail auto-sync queue.
func NewAutoSyncWorker(repository Repository, service *Service, logger *slog.Logger) *AutoSyncWorker {
	if logger == nil {
		logger = slog.Default()
	}
	return &AutoSyncWorker{repository: repository, service: service, logger: logger, now: time.Now}
}

// Handle processes a batch of Gmail auto-sync messages with partial failures.
func (worker *AutoSyncWorker) Handle(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: make([]events.SQSBatchItemFailure, 0)}
	for _, record := range event.Records {
		if err := worker.process(ctx, record.Body); err != nil {
			worker.logger.ErrorContext(ctx, "Gmail auto-sync message failed", "message_id", record.MessageId, "error_type", fmt.Sprintf("%T", err))
			response.BatchItemFailures = append(response.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: record.MessageId})
		}
	}
	return response, nil
}

func (worker *AutoSyncWorker) process(ctx context.Context, body string) error {
	var message AutoSyncMessage
	if err := json.Unmarshal([]byte(body), &message); err != nil {
		return fmt.Errorf("decode Gmail auto-sync message: %w", err)
	}
	if message.JobName != "gmailAutoSync" || message.UserID == "" || message.WalletID == "" ||
		message.IntegrationID == "" || message.LogicalRunID == "" || message.IdempotencyKey == "" {
		return errors.New("gmail auto-sync message is incomplete")
	}
	now := worker.now()
	claimed, err := worker.repository.ClaimAutoSync(ctx, message.IdempotencyKey, now, now.Add(-autoSyncClaimTimeout))
	if err != nil {
		return err
	}
	if !claimed {
		worker.logger.InfoContext(ctx, "duplicate Gmail auto-sync message ignored", "idempotency_key", message.IdempotencyKey)
		return nil
	}
	if _, err := worker.service.Sync(ctx, message.UserID, SyncRequest{WalletID: message.WalletID, LookbackDays: 1, MaxMessages: 100}); err != nil {
		return fmt.Errorf("sync Gmail account from queued job: %w", err)
	}
	if err := worker.repository.CompleteAutoSync(ctx, message.IdempotencyKey); err != nil {
		return err
	}
	worker.logger.InfoContext(ctx, "Gmail auto-sync message completed", "logical_run_id", message.LogicalRunID, "idempotency_key", message.IdempotencyKey)
	return nil
}
