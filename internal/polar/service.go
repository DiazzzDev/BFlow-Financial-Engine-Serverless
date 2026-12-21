package polar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	now    func() time.Time
}

type ContractError struct {
	StatusCode int
	Code       string
	Message    string
	Cause      error
}

func (e *ContractError) Error() string {
	return e.Message
}

func (e *ContractError) Unwrap() error {
	return e.Cause
}

func NewService(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{pool: pool, logger: logger, now: time.Now}
}

type eventPayload struct {
	Type      string                     `json:"type"`
	Timestamp string                     `json:"timestamp"`
	Data      map[string]json.RawMessage `json:"data"`
}

type subscription struct {
	id                     string
	status                 string
	planCode               string
	providerSubscriptionID *string
	providerCustomerID     *string
	providerProductID      *string
	trialEndsAt            *time.Time
	currentPeriodEnd       *time.Time
	nextBillingAt          *time.Time
	providerEventAt        *time.Time
	endsAt                 *time.Time
	canceledAt             *time.Time
	autoRenew              bool
	cancelAtPeriodEnd      bool
}

func (s *Service) Process(ctx context.Context, rawBody, eventID string) (bool, error) {
	var payload eventPayload
	if err := json.Unmarshal([]byte(rawBody), &payload); err != nil {
		return false, &ContractError{
			StatusCode: 404, Code: "RESOURCE_NOT_FOUND",
			Message: "Invalid Polar webhook payload", Cause: err,
		}
	}
	if strings.TrimSpace(payload.Type) == "" {
		return false, &ContractError{
			StatusCode: 404, Code: "RESOURCE_NOT_FOUND",
			Message: "Polar webhook type is required",
		}
	}
	if s.pool == nil {
		return false, fmt.Errorf("Postgres pool is required")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin Polar webhook transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	insert, err := tx.Exec(ctx,
		`INSERT INTO processed_payment_events (event_id, type) VALUES ($1, $2) ON CONFLICT (event_id) DO NOTHING`,
		eventID, payload.Type,
	)
	if err != nil {
		return false, fmt.Errorf("record Polar event: %w", err)
	}
	if insert.RowsAffected() == 0 {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit duplicate Polar event: %w", err)
		}
		return true, nil
	}

	data := payload.Data
	userID, err := resolveUser(ctx, tx, data, s.logger)
	if err != nil {
		return false, err
	}
	current, err := resolveSubscription(ctx, tx, data, userID)
	if err != nil {
		return false, err
	}

	eventAt := parseInstant(value(data, "modified_at"))
	if eventAt == nil {
		eventAt = parseInstant(payload.Timestamp)
	}
	if eventAt == nil {
		now := s.now()
		eventAt = &now
	}
	if current.providerEventAt != nil && current.providerEventAt.After(*eventAt) {
		s.logger.Info("Polar webhook out of order discarded",
			"event_id", eventID, "type", payload.Type, "user_id", userID)
		return false, tx.Commit(ctx)
	}

	if shouldDeactivateFree(current, payload.Type, data) {
		if err := deactivateFreeSubscription(ctx, tx, userID, current.id, *eventAt); err != nil {
			return false, err
		}
	}
	if payload.Type == "order.paid" {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit Polar payment event: %w", err)
		}
		return false, nil
	}
	applySubscription(current, payload.Type, data, *eventAt, s.now())
	if err := saveSubscription(ctx, tx, current, data, payload.Type); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit Polar webhook transaction: %w", err)
	}
	s.logger.Info("Polar webhook applied", "event_id", eventID, "type", payload.Type, "user_id", userID)
	return false, nil
}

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

func object(data map[string]json.RawMessage, key string) map[string]json.RawMessage {
	var result map[string]json.RawMessage
	_ = json.Unmarshal(data[key], &result)
	return result
}

func value(data map[string]json.RawMessage, key string) string {
	var result string
	_ = json.Unmarshal(data[key], &result)
	return result
}

func text(data map[string]json.RawMessage, key string) string {
	return strings.TrimSpace(value(data, key))
}

func parseInstant(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func instantOr(value string, fallback *time.Time) *time.Time {
	if parsed := parseInstant(value); parsed != nil {
		return parsed
	}
	return fallback
}

func stringOr(value string, fallback *string) *string {
	if value != "" {
		return &value
	}
	return fallback
}

func validUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	compact := strings.ReplaceAll(value, "-", "")
	if len(compact) != 32 {
		return false
	}
	for _, char := range compact {
		if !strings.ContainsRune("0123456789abcdefABCDEF", char) {
			return false
		}
	}
	return true
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}
