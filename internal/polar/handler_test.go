package polar

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

type fakeProcessor struct {
	duplicate bool
	err       error
	calls     int
}

func (p *fakeProcessor) Process(context.Context, string, string) (bool, error) {
	p.calls++
	return p.duplicate, p.err
}

func TestHandlerReturnsEmptyOKForDuplicatePolarDelivery(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := `{"type":"subscription.active"}`
	eventID := "evt_retry"
	timestamp := fmtTimestamp(now)
	processor := &fakeProcessor{duplicate: true}
	handler := NewHandler(processor, "secret", slog.New(slog.NewJSONHandler(io.Discard, nil)))
	handler.now = func() time.Time { return now }

	response, err := handler.Handle(context.Background(), functionURLRequest(body, eventID, timestamp, sign(body, eventID, timestamp, "secret")))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || response.Body != "" {
		t.Fatalf("response = (%d, %q), want empty 200", response.StatusCode, response.Body)
	}
	if processor.calls != 1 {
		t.Fatalf("processor calls = %d, want 1", processor.calls)
	}
}

func TestHandlerPreservesWebhookErrorStatusAndEnvelope(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := `{`
	eventID := "evt_bad"
	timestamp := fmtTimestamp(now)
	processor := &fakeProcessor{err: &ContractError{
		StatusCode: http.StatusConflict,
		Code:       "CONFLICT",
		Message:    "Polar webhook subscription could not be resolved",
	}}
	handler := NewHandler(processor, "secret", slog.New(slog.NewJSONHandler(io.Discard, nil)))
	handler.now = func() time.Time { return now }

	response, err := handler.Handle(context.Background(), functionURLRequest(body, eventID, timestamp, sign(body, eventID, timestamp, "secret")))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", response.StatusCode)
	}
	if !strings.Contains(response.Body, `"code":"CONFLICT"`) ||
		!strings.Contains(response.Body, `"path":"/api/v1/webhooks/polar"`) {
		t.Fatalf("error response does not match the API envelope: %s", response.Body)
	}
}

func TestHandlerRejectsInvalidSignatureBeforeProcessing(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	processor := &fakeProcessor{}
	handler := NewHandler(processor, "secret", slog.New(slog.NewJSONHandler(io.Discard, nil)))
	handler.now = func() time.Time { return now }

	response, err := handler.Handle(context.Background(), functionURLRequest(`{}`, "evt_bad", fmtTimestamp(now), "v1,invalid"))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusUnauthorized || processor.calls != 0 {
		t.Fatalf("response status=%d processor calls=%d, want 401 and no processing", response.StatusCode, processor.calls)
	}
}

func TestHandlerRejectsMalformedBase64Body(t *testing.T) {
	processor := &fakeProcessor{}
	handler := NewHandler(processor, "secret", slog.New(slog.NewJSONHandler(io.Discard, nil)))
	request := functionURLRequest("%%%invalid%%%", "evt_bad", fmtTimestamp(time.Now()), "signature")
	request.IsBase64Encoded = true

	response, err := handler.Handle(context.Background(), request)
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusBadRequest || processor.calls != 0 {
		t.Fatalf("response status=%d processor calls=%d, want 400 and no processing", response.StatusCode, processor.calls)
	}
}

func functionURLRequest(body, eventID, timestamp, signature string) events.LambdaFunctionURLRequest {
	return events.LambdaFunctionURLRequest{
		RawPath: "/api/v1/webhooks/polar",
		Headers: map[string]string{
			"Webhook-Id":        eventID,
			"Webhook-Timestamp": timestamp,
			"Webhook-Signature": signature,
		},
		Body: body,
		RequestContext: events.LambdaFunctionURLRequestContext{
			HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: http.MethodPost},
		},
	}
}

func fmtTimestamp(value time.Time) string {
	return strconv.FormatInt(value.Unix(), 10)
}
