package polar

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository stores processed Polar events and applies their state changes.
type PostgresRepository struct{ pool *pgxpool.Pool }

// NewRepository creates a Polar webhook repository backed by PostgreSQL.
func NewRepository(pool *pgxpool.Pool) *PostgresRepository { return &PostgresRepository{pool: pool} }

type subscription struct {
	id, status, planCode                                                              string
	providerSubscriptionID, providerCustomerID, providerProductID                     *string
	trialEndsAt, currentPeriodEnd, nextBillingAt, providerEventAt, endsAt, canceledAt *time.Time
	autoRenew, cancelAtPeriodEnd                                                      bool
}

// Process records and applies one Polar event atomically.
func (repository *PostgresRepository) Process(ctx context.Context, eventID string, payload eventPayload, eventAt, now time.Time, logger *slog.Logger) (bool, error) {
	if repository.pool == nil {
		return false, fmt.Errorf("postgres pool is required")
	}
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin Polar webhook transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	duplicate, err := recordEvent(ctx, tx, eventID, payload.Type)
	if err != nil {
		return false, fmt.Errorf("record Polar event: %w", err)
	}
	if duplicate {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit duplicate Polar event: %w", err)
		}
		return true, nil
	}
	userID, err := resolveUser(ctx, tx, payload.Data, logger)
	if err != nil {
		return false, err
	}
	current, err := resolveSubscription(ctx, tx, payload.Data, userID)
	if err != nil {
		return false, err
	}
	handled, err := applyEvent(ctx, tx, current, userID, payload, eventAt, now, logger, eventID)
	if err != nil {
		return false, err
	}
	if handled {
		return false, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit Polar webhook transaction: %w", err)
	}
	logger.Info("Polar webhook applied", "event_id", eventID, "type", payload.Type, "user_id", userID)
	return false, nil
}

func recordEvent(ctx context.Context, tx pgx.Tx, eventID, eventType string) (bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO processed_payment_events(event_id,type) VALUES($1,$2) ON CONFLICT(event_id) DO NOTHING`, eventID, eventType)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 0, nil
}

func applyEvent(ctx context.Context, tx pgx.Tx, current *subscription, userID string, payload eventPayload, eventAt, now time.Time, logger *slog.Logger, eventID string) (bool, error) {
	if current.providerEventAt != nil && current.providerEventAt.After(eventAt) {
		logger.Info("Polar webhook out of order discarded", "event_id", eventID, "type", payload.Type, "user_id", userID)
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit out-of-order Polar event: %w", err)
		}
		return true, nil
	}
	if shouldDeactivateFree(current, payload.Type, payload.Data) {
		if err := deactivateFreeSubscription(ctx, tx, userID, current.id, eventAt); err != nil {
			return false, err
		}
	}
	if payload.Type == "order.paid" {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit Polar payment event: %w", err)
		}
		return true, nil
	}
	applySubscription(current, payload.Type, payload.Data, eventAt, now)
	if err := saveSubscription(ctx, tx, current, payload.Data, payload.Type); err != nil {
		return false, err
	}
	return false, nil
}

func deactivateFreeSubscription(ctx context.Context, tx pgx.Tx, userID, incomingID string, eventAt time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE subscriptions s SET status='CANCELED',canceled_at=$3,auto_renew=false,ends_at=$3,next_billing_at=NULL,updated_at=now() FROM plans p WHERE p.id=s.plan_id AND s.user_id=$1::uuid AND s.status='ACTIVE' AND p.code='FREE' AND s.id<>$2::uuid`, userID, incomingID, eventAt)
	if err != nil {
		return fmt.Errorf("deactivate replaced free subscription: %w", err)
	}
	return nil
}

func saveSubscription(ctx context.Context, tx pgx.Tx, current *subscription, data map[string]json.RawMessage, eventType string) error {
	if eventType == "order.refunded" || eventType == "refund.created" || eventType == "subscription.revoked" {
		_, err := tx.Exec(ctx, `UPDATE subscriptions SET status=$2,ends_at=$3,auto_renew=$4,provider_event_at=$5,updated_at=now() WHERE id=$1::uuid`, current.id, current.status, current.endsAt, current.autoRenew, current.providerEventAt)
		if err != nil {
			return fmt.Errorf("update revoked Polar subscription: %w", err)
		}
		return nil
	}
	current.providerSubscriptionID = stringOr(value(data, "id"), current.providerSubscriptionID)
	_, err := tx.Exec(ctx, `UPDATE subscriptions SET status=$2,provider='polar',provider_subscription_id=$3,provider_customer_id=$4,provider_product_id=$5,trial_ends_at=$6,current_period_end=$7,next_billing_at=$8,provider_event_at=$9,ends_at=$10,canceled_at=$11,auto_renew=$12,cancel_at_period_end=$13,updated_at=now() WHERE id=$1::uuid`, current.id, current.status, current.providerSubscriptionID, current.providerCustomerID, current.providerProductID, current.trialEndsAt, current.currentPeriodEnd, current.nextBillingAt, current.providerEventAt, current.endsAt, current.canceledAt, current.autoRenew, current.cancelAtPeriodEnd)
	if err != nil {
		return fmt.Errorf("update Polar subscription: %w", err)
	}
	return nil
}
