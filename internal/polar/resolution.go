package polar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func resolveUser(ctx context.Context, tx pgx.Tx, data map[string]json.RawMessage, logger *slog.Logger) (string, error) {
	metadata := object(data, "metadata")
	metadataID := text(metadata, "userId")
	if validUUID(metadataID) {
		var userID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1::uuid`, metadataID).Scan(&userID)
		if err == nil {
			return userID, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("resolve Polar user by ID: %w", err)
		}
	} else if metadataID != "" {
		logger.Warn("Polar webhook contains malformed metadata.userId")
	}

	email := text(data, "customer_email")
	if email != "" {
		var userID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, email).Scan(&userID)
		if err == nil {
			return userID, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("resolve Polar user by email: %w", err)
		}
	}
	return "", &ContractError{
		StatusCode: 409, Code: "CONFLICT",
		Message: "Polar webhook user could not be resolved",
	}
}

func resolveSubscription(ctx context.Context, tx pgx.Tx, data map[string]json.RawMessage, userID string) (*subscription, error) {
	providerID := text(data, "subscription_id")
	if providerID == "" {
		providerID = text(data, "id")
	}
	if providerID != "" {
		found, err := findSubscription(ctx, tx,
			`WHERE s.provider_subscription_id = $1 LIMIT 1 FOR UPDATE OF s`, providerID)
		if err != nil || found != nil {
			return found, err
		}
	}
	checkoutID := text(data, "checkout_id")
	if checkoutID != "" {
		found, err := findSubscription(ctx, tx,
			`WHERE s.checkout_reference = $1 AND s.status = 'PENDING_ACTIVATION' LIMIT 1 FOR UPDATE OF s`, checkoutID)
		if err != nil || found != nil {
			return found, err
		}
	}
	found, err := findSubscription(ctx, tx,
		`WHERE s.user_id = $1::uuid AND s.provider = 'polar' ORDER BY s.created_at DESC LIMIT 1 FOR UPDATE OF s`, userID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, &ContractError{
			StatusCode: 409, Code: "CONFLICT",
			Message: "Polar webhook subscription could not be resolved",
		}
	}
	return found, nil
}

func findSubscription(ctx context.Context, tx pgx.Tx, clause string, args ...any) (*subscription, error) {
	row := tx.QueryRow(ctx, `
		SELECT s.id::text, s.status, p.code,
			s.provider_subscription_id, s.provider_customer_id, s.provider_product_id,
			s.trial_ends_at, s.current_period_end, s.next_billing_at, s.provider_event_at,
			s.ends_at, s.canceled_at, s.auto_renew, s.cancel_at_period_end
		FROM subscriptions s JOIN plans p ON p.id = s.plan_id `+clause, args...)

	var result subscription
	var providerID, customerID, productID pgtype.Text
	var trialEnd, periodEnd, nextBilling, eventAt, endsAt, canceledAt pgtype.Timestamptz
	err := row.Scan(&result.id, &result.status, &result.planCode,
		&providerID, &customerID, &productID, &trialEnd, &periodEnd,
		&nextBilling, &eventAt, &endsAt, &canceledAt,
		&result.autoRenew, &result.cancelAtPeriodEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find Polar subscription: %w", err)
	}
	result.providerSubscriptionID = textPointer(providerID)
	result.providerCustomerID = textPointer(customerID)
	result.providerProductID = textPointer(productID)
	result.trialEndsAt = timePointer(trialEnd)
	result.currentPeriodEnd = timePointer(periodEnd)
	result.nextBillingAt = timePointer(nextBilling)
	result.providerEventAt = timePointer(eventAt)
	result.endsAt = timePointer(endsAt)
	result.canceledAt = timePointer(canceledAt)
	return &result, nil
}

func shouldDeactivateFree(current *subscription, eventType string, data map[string]json.RawMessage) bool {
	if strings.EqualFold(current.planCode, "FREE") {
		return false
	}
	return eventType == "subscription.active" ||
		text(data, "status") == "active" ||
		text(data, "status") == "trialing"
}
