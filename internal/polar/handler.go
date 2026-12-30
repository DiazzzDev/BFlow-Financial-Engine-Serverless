package polar

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/response"
)

// Processor applies a verified provider webhook to subscription state.
type Processor interface {
	Process(context.Context, string, string) (bool, error)
}

// Handler verifies and dispatches Polar webhook requests.
type Handler struct {
	processor Processor
	secret    string
	logger    *slog.Logger
	now       func() time.Time
}

// NewHandler constructs the Polar webhook handler.
func NewHandler(processor Processor, secret string, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{processor: processor, secret: secret, logger: logger, now: time.Now}
}

// Handle verifies and processes one Polar webhook request.
func (h *Handler) Handle(ctx context.Context, request events.LambdaFunctionURLRequest) (events.LambdaFunctionURLResponse, error) {
	path := request.RawPath
	if path == "" {
		path = request.RequestContext.HTTP.Path
	}
	if request.RequestContext.HTTP.Method != http.MethodPost {
		return h.error(http.StatusMethodNotAllowed, "Method not allowed", path, "")
	}
	if path != "/api/v1/webhooks/polar" && path != "/api/v2/webhooks/polar" && path != "/webhooks/polar" {
		return h.error(http.StatusNotFound, "Endpoint not found", path, "RESOURCE_NOT_FOUND")
	}

	body := request.Body
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return h.error(http.StatusBadRequest, "Invalid Polar webhook payload", path, "BAD_REQUEST")
		}
		body = string(decoded)
	}
	eventID := header(request.Headers, "webhook-id")
	timestamp := header(request.Headers, "webhook-timestamp")
	signature := header(request.Headers, "webhook-signature")
	if err := VerifySignature(h.secret, body, eventID, timestamp, signature, h.now()); err != nil {
		return h.error(http.StatusUnauthorized, err.Error(), path, "UNAUTHORIZED")
	}

	duplicate, err := h.processor.Process(ctx, body, eventID)
	if err != nil {
		var contractError *ContractError
		if errors.As(err, &contractError) {
			return h.error(contractError.StatusCode, contractError.Message, path, contractError.Code)
		}
		h.logger.Error("Polar webhook processing failed", "event_id", eventID, "error", err)
		return h.error(http.StatusInternalServerError, "Internal server error", path, "INTERNAL_SERVER_ERROR")
	}
	if duplicate {
		h.logger.Info("Polar webhook duplicate discarded", "event_id", eventID)
	}
	return events.LambdaFunctionURLResponse{StatusCode: http.StatusOK}, nil
}

func (h *Handler) error(status int, message, path, code string) (events.LambdaFunctionURLResponse, error) {
	body, err := response.Marshal(response.Error(message, path, code))
	if err != nil {
		return events.LambdaFunctionURLResponse{}, fmt.Errorf("marshal webhook error response: %w", err)
	}
	return events.LambdaFunctionURLResponse{
		StatusCode: status,
		Headers:    map[string]string{"content-type": "application/json"},
		Body:       string(body),
	}, nil
}

func header(headers map[string]string, name string) string {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}
