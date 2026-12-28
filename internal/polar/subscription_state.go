package polar

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func deactivateFreeSubscription(ctx context.Context, tx pgx.Tx, userID, incomingID string, eventAt time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE subscriptions s
		SET status = 'CANCELED', canceled_at = $3, auto_renew = FALSE,
			ends_at = $3, next_billing_at = NULL, updated_at = now()
		FROM plans p
		WHERE p.id = s.plan_id AND s.user_id = $1::uuid
			AND s.status = 'ACTIVE' AND p.code = 'FREE' AND s.id <> $2::uuid`,
		userID, incomingID, eventAt)
	if err != nil {
		return fmt.Errorf("deactivate replaced free subscription: %w", err)
	}
	return nil
}

func applySubscription(current *subscription, eventType string, data map[string]json.RawMessage, eventAt, now time.Time) {
	if eventType == "order.paid" {
		return
	}
	if eventType == "order.refunded" || eventType == "refund.created" || eventType == "subscription.revoked" {
		current.status = "CANCELED"
		current.endsAt = &eventAt
		current.autoRenew = false
		current.providerEventAt = &eventAt
		return
	}

	current.providerSubscriptionID = stringOr(value(data, "id"), current.providerSubscriptionID)
	current.providerCustomerID = stringOr(value(data, "customer_id"), current.providerCustomerID)
	current.providerProductID = stringOr(value(data, "product_id"), current.providerProductID)
	current.trialEndsAt = instantOr(value(data, "trial_end"), current.trialEndsAt)
	current.currentPeriodEnd = instantOr(value(data, "current_period_end"), current.currentPeriodEnd)
	if text(data, "status") == "trialing" && current.trialEndsAt != nil {
		current.nextBillingAt = current.trialEndsAt
	} else {
		current.nextBillingAt = current.currentPeriodEnd
	}
	if raw, exists := data["cancel_at_period_end"]; exists && string(raw) != "null" {
		var cancelAtPeriodEnd bool
		if json.Unmarshal(raw, &cancelAtPeriodEnd) == nil {
			current.cancelAtPeriodEnd = cancelAtPeriodEnd
		}
	}
	current.providerEventAt = &eventAt

	status := text(data, "status")
	switch {
	case eventType == "subscription.past_due" || status == "past_due" || status == "unpaid":
		current.status = "PAST_DUE"
	case eventType == "subscription.canceled" || status == "canceled":
		current.canceledAt = &eventAt
		current.autoRenew = false
		current.endsAt = instantOr(value(data, "ends_at"), current.currentPeriodEnd)
		if current.endsAt != nil && current.endsAt.After(now) {
			current.status = "ACTIVE"
		} else {
			current.status = "CANCELED"
		}
	case status == "incomplete_expired":
		current.status = "EXPIRED"
		current.autoRenew = false
	case status == "incomplete":
		current.status = "PENDING_ACTIVATION"
	case eventType == "subscription.uncanceled":
		current.canceledAt = nil
		current.endsAt = nil
		current.cancelAtPeriodEnd = false
		current.autoRenew = true
		current.status = "ACTIVE"
	case eventType == "subscription.active" || status == "active" || status == "trialing":
		current.status = "ACTIVE"
		current.autoRenew = !current.cancelAtPeriodEnd
	}
}

func saveSubscription(ctx context.Context, tx pgx.Tx, current *subscription, data map[string]json.RawMessage, eventType string) error {
	if eventType == "order.refunded" || eventType == "refund.created" || eventType == "subscription.revoked" {
		_, err := tx.Exec(ctx, `
			UPDATE subscriptions SET status = $2, ends_at = $3,
				auto_renew = $4, provider_event_at = $5, updated_at = now()
			WHERE id = $1::uuid`,
			current.id, current.status, current.endsAt, current.autoRenew, current.providerEventAt)
		if err != nil {
			return fmt.Errorf("update revoked Polar subscription: %w", err)
		}
		return nil
	}
	current.providerSubscriptionID = stringOr(value(data, "id"), current.providerSubscriptionID)
	_, err := tx.Exec(ctx, `
		UPDATE subscriptions SET
			status = $2, provider = 'polar', provider_subscription_id = $3,
			provider_customer_id = $4, provider_product_id = $5,
			trial_ends_at = $6, current_period_end = $7, next_billing_at = $8,
			provider_event_at = $9, ends_at = $10, canceled_at = $11,
			auto_renew = $12, cancel_at_period_end = $13, updated_at = now()
		WHERE id = $1::uuid`,
		current.id, current.status, current.providerSubscriptionID, current.providerCustomerID,
		current.providerProductID, current.trialEndsAt, current.currentPeriodEnd,
		current.nextBillingAt, current.providerEventAt, current.endsAt, current.canceledAt,
		current.autoRenew, current.cancelAtPeriodEnd)
	if err != nil {
		return fmt.Errorf("update Polar subscription: %w", err)
	}
	return nil
}
