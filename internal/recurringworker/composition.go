package recurringworker

import (
	"context"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
	"github.com/diazzzdev/bflow-serverless/internal/recurring"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventHandler is the public type used by this package.
type EventHandler func(context.Context, events.CloudWatchEvent) error

// NewHandler constructs a new Handler.
func NewHandler(ctx context.Context, pool *pgxpool.Pool, config aws.Config, emailSettings effects.EmailSettings) (EventHandler, error) {
	limits, err := recurring.ExecutionLimitsFromEnvironment()
	if err != nil {
		return nil, err
	}
	writer := transactions.NewWriteService(transactions.NewWriteRepository(pool, pool))
	creator := transactionCreator{service: writer}
	notifier, failureMailer, err := effects.NewAWSNotificationDispatcher(ctx, config,
		transactions.NewWriteNotificationStore(pool), emailSettings)
	if err != nil {
		return nil, err
	}
	logger := logging.New()
	service := recurring.NewServiceWithEffectsAndLimits(recurring.NewRepository(pool, pool), creator,
		logger, notifier, failureMailer, limits)
	worker := recurring.NewHandler(service).Handle
	return withRecurringLock(pool, logger, worker), nil
}

type transactionCreator struct{ service transactions.WriteService }

func (creator transactionCreator) Create(ctx context.Context, tx idempotency.Transaction,
	item recurring.Scheduled, today time.Time) error {
	input := transactions.WriteInput{
		Title: item.Title, Description: item.Description, Amount: item.Amount,
		Date: today.Format("2006-01-02"), WalletID: item.WalletID, CategoryID: item.CategoryID,
		Source: "recurring", Language: item.Language, Recurring: true,
	}
	_, err := creator.service.Create(ctx, tx, item.UserID, input, strings.ToLower(item.Type))
	return err
}
