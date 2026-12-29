package subscriptions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// ErrReminderUncertain marks an effect whose outcome needs manual review.
var ErrReminderUncertain = errors.New("renewal reminder contains an uncertain prior effect; review required")

// ReminderDetails is the persisted context required to process one reminder.
type ReminderDetails struct {
	Key, UserID, SubscriptionID, PlanID, PlanName, BillingPeriod, BillingAmount string
	Email, UserName, Language, CheckoutURL, CurrentCheckoutURL                  string
	NextBillingAt                                                               time.Time
}

// ReminderWorkerRepository stores the staged, idempotent reminder workflow.
type ReminderWorkerRepository interface {
	BeginReminder(context.Context, string) (bool, error)
	LoadReminder(context.Context, string) (ReminderDetails, error)
	BeginReminderStage(context.Context, string, string) (bool, error)
	ExistingRenewalCheckout(context.Context, string, string) (string, string, bool, error)
	InsertReminderCheckout(context.Context, string, User, Plan, Checkout, time.Time) (string, error)
	CompleteReminderCheckout(context.Context, string, string, string) error
	CompleteReminderStage(context.Context, string, string) error
	RecordReminderFailure(context.Context, string, string, error) error
	PersistReminderNotification(context.Context, string, string, string, string, string) (string, error)
	CompleteReminder(context.Context, string, string, time.Time) error
}

// ReminderMailer sends the email stage of a renewal reminder.
type ReminderMailer interface {
	SendRenewalReminder(context.Context, effects.RenewalReminderEmail) error
}

// ReminderNotifier dispatches the in-app notification stage.
type ReminderNotifier interface {
	Dispatch(context.Context, effects.Notification) error
}

// ReminderWorker processes each renewal reminder as an idempotent staged workflow.
type ReminderWorker struct {
	repository ReminderWorkerRepository
	provider   Provider
	mailer     ReminderMailer
	notifier   ReminderNotifier
	logger     *slog.Logger
	now        func() time.Time
}

// NewReminderWorker creates the SQS reminder consumer.
func NewReminderWorker(repository ReminderWorkerRepository, provider Provider, mailer ReminderMailer, notifier ReminderNotifier, logger *slog.Logger) *ReminderWorker {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReminderWorker{repository: repository, provider: provider, mailer: mailer, notifier: notifier, logger: logger, now: time.Now}
}

// Handle processes all messages in an SQS batch.
func (worker *ReminderWorker) Handle(ctx context.Context, event events.SQSEvent) error {
	for _, record := range event.Records {
		var message ReminderMessage
		if err := json.Unmarshal([]byte(record.Body), &message); err != nil {
			return fmt.Errorf("decode renewal reminder message %s: %w", record.MessageId, err)
		}
		if message.JobName != "sendRenewalReminders" || message.IdempotencyKey == "" || message.UserID == "" || message.SubscriptionID == "" {
			return fmt.Errorf("invalid renewal reminder message %s", record.MessageId)
		}
		if err := worker.Process(ctx, message); err != nil {
			return fmt.Errorf("process renewal reminder %s: %w", message.IdempotencyKey, err)
		}
	}
	return nil
}

// Process advances one reminder through its persisted idempotent stages.
func (worker *ReminderWorker) Process(ctx context.Context, message ReminderMessage) error {
	started := worker.now()
	claimed, err := worker.repository.BeginReminder(ctx, message.IdempotencyKey)
	if err != nil {
		return err
	}
	if !claimed {
		worker.logger.InfoContext(ctx, "duplicate renewal reminder skipped", "idempotency_key", message.IdempotencyKey)
		return nil
	}
	details, err := worker.repository.LoadReminder(ctx, message.IdempotencyKey)
	if err != nil {
		return worker.fail(ctx, message.IdempotencyKey, "job", err)
	}
	checkoutURL, err := worker.checkout(ctx, message.IdempotencyKey, details)
	if err != nil {
		return err
	}
	if err := worker.sendEmail(ctx, message.IdempotencyKey, details, checkoutURL); err != nil {
		return err
	}
	if err := worker.sendNotification(ctx, message.IdempotencyKey, details); err != nil {
		return err
	}
	if err := worker.repository.CompleteReminder(ctx, message.IdempotencyKey, details.SubscriptionID, worker.now()); err != nil {
		return worker.fail(ctx, message.IdempotencyKey, "job", err)
	}
	worker.logger.InfoContext(ctx, "renewal reminder processed", "job", "sendRenewalReminders", "idempotency_key", message.IdempotencyKey, "duration_ms", worker.now().Sub(started).Milliseconds())
	return nil
}

func (worker *ReminderWorker) checkout(ctx context.Context, key string, details ReminderDetails) (string, error) {
	if details.BillingPeriod != "YEARLY" {
		return details.CurrentCheckoutURL, nil
	}
	run, err := worker.repository.BeginReminderStage(ctx, key, "checkout")
	if err != nil {
		return "", worker.fail(ctx, key, "checkout", err)
	}
	if !run {
		persisted, err := worker.repository.LoadReminder(ctx, key)
		if err != nil {
			return "", worker.fail(ctx, key, "checkout", err)
		}
		return persisted.CheckoutURL, nil
	}
	existingURL, existingSubscription, found, err := worker.repository.ExistingRenewalCheckout(ctx, details.UserID, details.PlanID)
	if err != nil {
		return "", worker.fail(ctx, key, "checkout", err)
	}
	checkoutURL, subscriptionID := existingURL, existingSubscription
	if !found {
		user, plan, err := worker.repositoryCheckoutContext(ctx, details)
		if err != nil {
			return "", worker.fail(ctx, key, "checkout", err)
		}
		checkout, err := worker.provider.CreateCheckout(ctx, user, plan)
		if err != nil {
			return "", worker.fail(ctx, key, "checkout", err)
		}
		subscriptionID, err = worker.repository.InsertReminderCheckout(ctx, key, user, plan, checkout, worker.now())
		if err != nil {
			return "", worker.fail(ctx, key, "checkout", err)
		}
		checkoutURL = checkout.URL
	}
	if err := worker.repository.CompleteReminderCheckout(ctx, key, checkoutURL, subscriptionID); err != nil {
		return "", worker.fail(ctx, key, "checkout", err)
	}
	return checkoutURL, nil
}

func (worker *ReminderWorker) sendEmail(ctx context.Context, key string, details ReminderDetails, checkoutURL string) error {
	run, err := worker.repository.BeginReminderStage(ctx, key, "email")
	if err != nil {
		return worker.fail(ctx, key, "email", err)
	}
	if !run {
		return nil
	}
	if worker.mailer == nil {
		return worker.fail(ctx, key, "email", errors.New("renewal reminder mailer is required"))
	}
	message := effects.RenewalReminderEmail{To: details.Email, UserName: details.UserName, PlanName: details.PlanName, Amount: details.BillingAmount, RenewalDate: details.NextBillingAt.UTC().Format(time.RFC3339Nano), CheckoutURL: checkoutURL, Language: details.Language}
	if err := worker.mailer.SendRenewalReminder(ctx, message); err != nil {
		return worker.fail(ctx, key, "email", err)
	}
	if err := worker.repository.CompleteReminderStage(ctx, key, "email"); err != nil {
		return worker.fail(ctx, key, "email", err)
	}
	return nil
}

func (worker *ReminderWorker) sendNotification(ctx context.Context, key string, details ReminderDetails) error {
	run, err := worker.repository.BeginReminderStage(ctx, key, "notification")
	if err != nil {
		return worker.fail(ctx, key, "notification", err)
	}
	if !run {
		return nil
	}
	language := details.Language
	if !strings.EqualFold(language, "en") {
		language = "es"
	}
	title, err := i18n.Message("notification.subscriptionRenewal.title", language)
	if err != nil {
		return worker.fail(ctx, key, "notification", err)
	}
	body, err := i18n.Message("notification.subscriptionRenewal.message", language)
	if err != nil {
		return worker.fail(ctx, key, "notification", err)
	}
	body = fmt.Sprintf(body, details.PlanName, details.NextBillingAt.UTC().Format(time.RFC3339Nano))
	notificationID, err := worker.repository.PersistReminderNotification(ctx, key, details.UserID, details.SubscriptionID, title, body)
	if err != nil {
		return worker.fail(ctx, key, "notification", err)
	}
	if worker.notifier != nil {
		if err := worker.notifier.Dispatch(ctx, effects.Notification{ID: notificationID, UserID: details.UserID, Type: "SUBSCRIPTION_RENEWAL", Title: title, Message: body}); err != nil {
			return worker.fail(ctx, key, "notification", err)
		}
	}
	if err := worker.repository.CompleteReminderStage(ctx, key, "notification"); err != nil {
		return worker.fail(ctx, key, "notification", err)
	}
	return nil
}

func (worker *ReminderWorker) fail(ctx context.Context, key, stage string, cause error) error {
	if recordErr := worker.repository.RecordReminderFailure(ctx, key, stage, cause); recordErr != nil {
		return errors.Join(cause, recordErr)
	}
	worker.logger.ErrorContext(ctx, "renewal reminder moved to review", "idempotency_key", key, "stage", stage, "error", cause)
	return fmt.Errorf("%w: %v", ErrReminderUncertain, cause)
}

func notificationUUID(key string) string {
	sum := sha256.Sum256([]byte(key))
	value := hex.EncodeToString(sum[:16])
	return value[:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:]
}

type checkoutContextRepository interface {
	CheckoutContext(context.Context, string, string) (User, Plan, error)
}

func (worker *ReminderWorker) repositoryCheckoutContext(ctx context.Context, details ReminderDetails) (User, Plan, error) {
	repository, ok := worker.repository.(checkoutContextRepository)
	if !ok {
		return User{}, Plan{}, errors.New("subscription checkout context is unavailable")
	}
	return repository.CheckoutContext(ctx, details.UserID, details.PlanID)
}
