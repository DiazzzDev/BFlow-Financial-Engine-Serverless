package polar

import (
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

//nolint:funlen,gocyclo // Provider event transitions keep status and timestamp precedence explicit.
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
