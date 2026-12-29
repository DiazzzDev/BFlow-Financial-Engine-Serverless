package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func (repository *postgresRepository) BeginReminder(ctx context.Context, key string) (bool, error) {
	command, err := repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET state='IN_PROGRESS',updated_at=now() WHERE idempotency_key=$1 AND state='QUEUED'`, key)
	if err != nil {
		return false, fmt.Errorf("claim renewal reminder: %w", err)
	}
	if command.RowsAffected() > 0 {
		return true, nil
	}
	var state string
	if err := repository.database.QueryRow(ctx, `SELECT state FROM subscription_reminder_jobs WHERE idempotency_key=$1`, key).Scan(&state); err != nil {
		return false, fmt.Errorf("read renewal reminder state: %w", err)
	}
	if state == "COMPLETED" {
		return false, nil
	}
	return false, ErrReminderUncertain
}

func (repository *postgresRepository) LoadReminder(ctx context.Context, key string) (ReminderDetails, error) {
	var details ReminderDetails
	var currentURL, storedURL pgtype.Text
	err := repository.database.QueryRow(ctx, `SELECT r.idempotency_key,r.user_id::text,r.subscription_id::text,s.plan_id::text,p.name,p.billing_period,s.billing_amount::text,u.email,COALESCE(u.name,''),COALESCE(u.language,'es'),r.checkout_url,s.checkout_url,s.next_billing_at
		FROM subscription_reminder_jobs r JOIN subscriptions s ON s.id=r.subscription_id JOIN plans p ON p.id=s.plan_id JOIN users u ON u.id=s.user_id WHERE r.idempotency_key=$1`, key).Scan(&details.Key, &details.UserID, &details.SubscriptionID, &details.PlanID, &details.PlanName, &details.BillingPeriod, &details.BillingAmount, &details.Email, &details.UserName, &details.Language, &storedURL, &currentURL, &details.NextBillingAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReminderDetails{}, ErrSubscriptionNotFound
	}
	if err != nil {
		return ReminderDetails{}, fmt.Errorf("load renewal reminder details: %w", err)
	}
	if storedURL.Valid {
		details.CheckoutURL = storedURL.String
	}
	if currentURL.Valid {
		details.CurrentCheckoutURL = currentURL.String
	}
	return details, nil
}

func (repository *postgresRepository) BeginReminderStage(ctx context.Context, key, stage string) (bool, error) {
	column, err := reminderStageColumn(stage)
	if err != nil {
		return false, err
	}
	command, err := repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET `+column+`='IN_PROGRESS',updated_at=now() WHERE idempotency_key=$1 AND `+column+`='PENDING'`, key)
	if err != nil {
		return false, fmt.Errorf("begin renewal reminder %s step: %w", stage, err)
	}
	if command.RowsAffected() > 0 {
		return true, nil
	}
	var state string
	if err := repository.database.QueryRow(ctx, `SELECT `+column+` FROM subscription_reminder_jobs WHERE idempotency_key=$1`, key).Scan(&state); err != nil {
		return false, fmt.Errorf("read renewal reminder %s step: %w", stage, err)
	}
	if state == "COMPLETED" || state == "NOT_REQUIRED" {
		return false, nil
	}
	return false, ErrReminderUncertain
}

func (repository *postgresRepository) ExistingRenewalCheckout(ctx context.Context, userID, planID string) (string, string, bool, error) {
	var url, subscriptionID string
	err := repository.database.QueryRow(ctx, `SELECT checkout_url,id::text FROM subscriptions WHERE user_id=$1::uuid AND plan_id=$2::uuid AND status='PENDING_ACTIVATION' AND checkout_reference IS NOT NULL AND checkout_url IS NOT NULL ORDER BY created_at DESC LIMIT 1`, userID, planID).Scan(&url, &subscriptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("find existing renewal checkout: %w", err)
	}
	return url, subscriptionID, true, nil
}

func (repository *postgresRepository) InsertReminderCheckout(ctx context.Context, _ string, user User, plan Plan, checkout Checkout, createdAt time.Time) (string, error) {
	return repository.CreatePending(ctx, user.ID, plan, checkout, createdAt)
}

func (repository *postgresRepository) CompleteReminderCheckout(ctx context.Context, key, checkoutURL, subscriptionID string) error {
	_, err := repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET checkout_state='COMPLETED',checkout_url=$2,checkout_subscription_id=$3::uuid,updated_at=now() WHERE idempotency_key=$1 AND checkout_state='IN_PROGRESS'`, key, checkoutURL, subscriptionID)
	if err != nil {
		return fmt.Errorf("complete renewal checkout step: %w", err)
	}
	return nil
}

func (repository *postgresRepository) CompleteReminderStage(ctx context.Context, key, stage string) error {
	column, err := reminderStageColumn(stage)
	if err != nil {
		return err
	}
	_, err = repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET `+column+`='COMPLETED',updated_at=now() WHERE idempotency_key=$1 AND `+column+`='IN_PROGRESS'`, key)
	if err != nil {
		return fmt.Errorf("complete renewal reminder %s step: %w", stage, err)
	}
	return nil
}

func (repository *postgresRepository) RecordReminderFailure(ctx context.Context, key, stage string, cause error) error {
	column, err := reminderStageColumn(stage)
	if err != nil {
		column = ""
	}
	if column == "" {
		_, err = repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET state='REVIEW',last_error=left($2,512),updated_at=now() WHERE idempotency_key=$1`, key, cause.Error())
	} else {
		_, err = repository.database.Exec(ctx, `UPDATE subscription_reminder_jobs SET state='REVIEW',`+column+`='REVIEW',last_error=left($2,512),updated_at=now() WHERE idempotency_key=$1`, key, cause.Error())
	}
	if err != nil {
		return fmt.Errorf("record renewal reminder review state: %w", err)
	}
	return nil
}

func (repository *postgresRepository) PersistReminderNotification(ctx context.Context, key, userID, _ string, title, message string) (string, error) {
	id := notificationUUID(key)
	_, err := repository.database.Exec(ctx, `INSERT INTO notifications(id,user_id,type,title,message,reference_id,"read",created_at) VALUES($1::uuid,$2::uuid,'SUBSCRIPTION_RENEWAL',$3,$4,NULL,false,now()) ON CONFLICT(id) DO NOTHING`, id, userID, title, message)
	if err != nil {
		return "", fmt.Errorf("persist renewal notification: %w", err)
	}
	return id, nil
}

func (repository *postgresRepository) CompleteReminder(ctx context.Context, key, subscriptionID string, now time.Time) error {
	_, err := repository.database.Exec(ctx, `WITH completed AS (UPDATE subscription_reminder_jobs SET state='COMPLETED',updated_at=$3 WHERE idempotency_key=$1 AND state='IN_PROGRESS' RETURNING subscription_id) UPDATE subscriptions s SET reminder_sent_at=COALESCE(s.reminder_sent_at,$3),updated_at=$3 FROM completed WHERE s.id=completed.subscription_id AND s.id=$2::uuid`, key, subscriptionID, now)
	if err != nil {
		return fmt.Errorf("complete renewal reminder: %w", err)
	}
	return nil
}

func reminderStageColumn(stage string) (string, error) {
	switch stage {
	case "checkout":
		return "checkout_state", nil
	case "email":
		return "email_state", nil
	case "notification":
		return "notification_state", nil
	default:
		return "", fmt.Errorf("unknown renewal reminder stage %q", stage)
	}
}

type reminderNotificationStore struct {
	database pg.Queryer
	executor interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	}
}

// NewReminderNotificationStore creates the in-app notification persistence adapter.
func NewReminderNotificationStore(database pg.Queryer, executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}) effects.NotificationStore {
	return &reminderNotificationStore{database: database, executor: executor}
}
func (store *reminderNotificationStore) Recipient(ctx context.Context, userID string) (effects.Recipient, error) {
	var recipient effects.Recipient
	err := store.database.QueryRow(ctx, `SELECT email,COALESCE(name,''),COALESCE(language,'es') FROM users WHERE id=$1::uuid`, userID).Scan(&recipient.Email, &recipient.Name, &recipient.Language)
	if err != nil {
		return effects.Recipient{}, fmt.Errorf("load renewal notification recipient: %w", err)
	}
	return recipient, nil
}
func (store *reminderNotificationStore) EnabledTokens(ctx context.Context, userID string) ([]effects.DeviceToken, error) {
	rows, err := store.database.Query(ctx, `SELECT id::text,token FROM notification_device_tokens WHERE user_id=$1::uuid AND enabled=true`, userID)
	if err != nil {
		return nil, fmt.Errorf("load renewal notification devices: %w", err)
	}
	defer rows.Close()
	tokens := make([]effects.DeviceToken, 0)
	for rows.Next() {
		var token effects.DeviceToken
		if err := rows.Scan(&token.ID, &token.Token); err != nil {
			return nil, fmt.Errorf("scan renewal notification device: %w", err)
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate renewal notification devices: %w", err)
	}
	return tokens, nil
}
func (store *reminderNotificationStore) DisableToken(ctx context.Context, id string) error {
	_, err := store.executor.Exec(ctx, `UPDATE notification_device_tokens SET enabled=false,updated_at=now() WHERE id=$1::uuid`, id)
	if err != nil {
		return fmt.Errorf("disable invalid renewal device token: %w", err)
	}
	return nil
}
