package subscriptions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *postgresRepository) FlagOverdue(ctx context.Context, threshold time.Time) (int64, error) {
	command, err := repository.database.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED',updated_at=now() WHERE status='ACTIVE' AND next_billing_at < $1`, threshold)
	if err != nil {
		return 0, fmt.Errorf("update overdue subscriptions: %w", err)
	}
	return command.RowsAffected(), nil
}

func (repository *postgresRepository) ReconcilePending(ctx context.Context, staleBefore, localToday time.Time) (int64, error) {
	command, err := repository.database.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED',updated_at=now() WHERE status='PENDING_ACTIVATION' AND provider='polar' AND created_at < $1 AND (created_at AT TIME ZONE 'America/El_Salvador')::date < $2::date`, staleBefore, localToday)
	if err != nil {
		return 0, fmt.Errorf("expire stale Polar checkouts: %w", err)
	}
	return command.RowsAffected(), nil
}

func (repository *postgresRepository) ReminderCandidates(ctx context.Context, from, to time.Time, period string) ([]ReminderCandidate, error) {
	rows, err := repository.database.Query(ctx, `SELECT s.user_id::text,s.id::text,s.plan_id::text,p.billing_period,p.name,s.billing_amount::text,s.checkout_url,s.next_billing_at
		FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.status='ACTIVE' AND s.next_billing_at BETWEEN $1 AND $2
		AND s.reminder_sent_at IS NULL AND p.billing_period=$3 ORDER BY s.next_billing_at,s.id`, from, to, period)
	if err != nil {
		return nil, fmt.Errorf("query renewal reminder candidates: %w", err)
	}
	defer rows.Close()
	items := make([]ReminderCandidate, 0)
	for rows.Next() {
		var item ReminderCandidate
		if err := rows.Scan(&item.UserID, &item.SubscriptionID, &item.PlanID, &item.BillingPeriod, &item.PlanName, &item.BillingAmount, &item.CheckoutURL, &item.NextBillingAt); err != nil {
			return nil, fmt.Errorf("scan reminder candidate: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reminder candidates: %w", err)
	}
	return items, nil
}

func (repository *postgresRepository) QueueReminder(ctx context.Context, candidate ReminderCandidate, runID string) (ReminderMessage, bool, error) {
	key := reminderKey(candidate)
	initialCheckoutState := "NOT_REQUIRED"
	if candidate.BillingPeriod == "YEARLY" {
		initialCheckoutState = "PENDING"
	}
	command, err := repository.database.Exec(ctx, `INSERT INTO subscription_reminder_jobs(idempotency_key,job_name,user_id,subscription_id,next_billing_at,billing_period,logical_run_id,checkout_state)
		VALUES($1,'sendRenewalReminders',$2::uuid,$3::uuid,$4,$5,$6,$7) ON CONFLICT(idempotency_key) DO NOTHING`, key, candidate.UserID, candidate.SubscriptionID, candidate.NextBillingAt, candidate.BillingPeriod, runID, initialCheckoutState)
	if err != nil {
		return ReminderMessage{}, false, fmt.Errorf("persist reminder idempotency: %w", err)
	}
	shouldSend := command.RowsAffected() > 0
	if !shouldSend {
		var state string
		if err := repository.database.QueryRow(ctx, `SELECT state FROM subscription_reminder_jobs WHERE idempotency_key=$1`, key).Scan(&state); err != nil {
			if err == pgx.ErrNoRows {
				return ReminderMessage{}, false, err
			}
			return ReminderMessage{}, false, fmt.Errorf("read reminder job state: %w", err)
		}
		shouldSend = state == "QUEUED"
	}
	message := ReminderMessage{JobName: "sendRenewalReminders", UserID: candidate.UserID, SubscriptionID: candidate.SubscriptionID, LogicalRunID: runID, IdempotencyKey: key}
	return message, shouldSend, nil
}
