package polar

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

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
