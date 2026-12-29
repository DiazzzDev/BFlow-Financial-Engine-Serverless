package polar

import (
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestTrialActivationAndRevocationMatchSubscriptionTransitions(t *testing.T) {
	trialEnd := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	periodEnd := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	current := &subscription{
		status:           "PENDING_ACTIVATION",
		autoRenew:        true,
		currentPeriodEnd: &periodEnd,
	}
	data := map[string]json.RawMessage{
		"status":             json.RawMessage(`"trialing"`),
		"trial_end":          json.RawMessage(`"2026-12-20T00:00:00Z"`),
		"current_period_end": json.RawMessage(`"2027-01-20T00:00:00Z"`),
	}
	eventAt := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	applySubscription(current, "subscription.created", data, eventAt, eventAt)
	if current.status != "ACTIVE" || current.nextBillingAt == nil || !current.nextBillingAt.Equal(trialEnd) {
		t.Fatalf("trial result: status=%q nextBilling=%v", current.status, current.nextBillingAt)
	}

	applySubscription(current, "subscription.revoked", nil, eventAt, eventAt)
	if current.status != "CANCELED" || current.endsAt == nil || !current.endsAt.Equal(eventAt) || current.autoRenew {
		t.Fatalf("revocation result: %+v", current)
	}
}
