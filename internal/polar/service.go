package polar

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// Service verifies and applies provider webhook events.
type Service struct {
	repository Repository
	logger     *slog.Logger
	now        func() time.Time
}

// ContractError represents a provider event that violates the webhook contract.
type ContractError struct {
	StatusCode int
	Code       string
	Message    string
	Cause      error
}

func (err *ContractError) Error() string { return err.Message }
func (err *ContractError) Unwrap() error { return err.Cause }

type eventPayload struct {
	Type      string                     `json:"type"`
	Timestamp string                     `json:"timestamp"`
	Data      map[string]json.RawMessage `json:"data"`
}

// Repository applies a parsed Polar event in the application's database.
type Repository interface {
	Process(context.Context, string, eventPayload, time.Time, time.Time, *slog.Logger) (bool, error)
}

// NewService creates the Polar webhook application service.
func NewService(repository Repository, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repository: repository, logger: logger, now: time.Now}
}

// Process validates and applies one signed, already-authenticated Polar webhook.
func (service *Service) Process(ctx context.Context, rawBody, eventID string) (bool, error) {
	var payload eventPayload
	if err := json.Unmarshal([]byte(rawBody), &payload); err != nil {
		return false, &ContractError{StatusCode: 404, Code: "RESOURCE_NOT_FOUND", Message: "Invalid Polar webhook payload", Cause: err}
	}
	if strings.TrimSpace(payload.Type) == "" {
		return false, &ContractError{StatusCode: 404, Code: "RESOURCE_NOT_FOUND", Message: "Polar webhook type is required"}
	}
	if service.repository == nil {
		return false, fmt.Errorf("polar repository is required")
	}
	eventAt := parseInstant(value(payload.Data, "modified_at"))
	if eventAt == nil {
		eventAt = parseInstant(payload.Timestamp)
	}
	if eventAt == nil {
		now := service.now()
		eventAt = &now
	}
	return service.repository.Process(ctx, eventID, payload, *eventAt, service.now(), service.logger)
}
