package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestJSONPreservesEnvelopeFieldsAndHeaders(t *testing.T) {
	response, err := JSON(http.StatusOK, Success("Categories retrieved.", []string{"food"}, "/categories"))
	if err != nil {
		t.Fatalf("JSON() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || response.Headers["content-type"] != "application/json" {
		t.Fatalf("response status/headers = %d/%#v", response.StatusCode, response.Headers)
	}
	var envelope Envelope
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if !envelope.Success || envelope.Message != "Categories retrieved." || envelope.Path != "/categories" {
		t.Fatalf("success envelope = %#v", envelope)
	}
	if envelope.Timestamp.Location() != time.UTC || envelope.Timestamp.IsZero() {
		t.Fatalf("envelope timestamp = %v, want UTC timestamp", envelope.Timestamp)
	}
	if !strings.Contains(response.Body, `"data":["food"]`) {
		t.Fatalf("response body = %s", response.Body)
	}
}

func TestErrorResponseMapsWrappedTypedErrors(t *testing.T) {
	cause := errors.New("record missing")
	apiError := NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "User not found", cause)
	response, err := ErrorResponse(fmt.Errorf("resolve user: %w", apiError), "/users/me")
	if err != nil {
		t.Fatalf("ErrorResponse() error = %v", err)
	}
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusNotFound)
	}
	var envelope Envelope
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if envelope.Success || envelope.Code != "RESOURCE_NOT_FOUND" || envelope.Path != "/users/me" {
		t.Fatalf("error envelope = %#v", envelope)
	}
	if !errors.Is(apiError, cause) {
		t.Fatal("APIError should unwrap its cause")
	}
}

func TestErrorResponseRejectsUntypedErrors(t *testing.T) {
	if _, err := ErrorResponse(errors.New("unexpected"), "/path"); !errors.Is(err, ErrUnmapped) {
		t.Fatalf("ErrorResponse() error = %v, want ErrUnmapped", err)
	}
	var typedNil *APIError
	if _, err := ErrorResponse(typedNil, "/path"); !errors.Is(err, ErrUnmapped) {
		t.Fatalf("ErrorResponse() error for typed nil = %v, want ErrUnmapped", err)
	}
}

func TestAuthorizationErrorMapsCommonAuthorizationFailures(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		headers map[string]string
		status  int
		code    string
		message string
	}{
		{name: "user missing", err: ErrUserNotFound, status: http.StatusNotFound, code: "RESOURCE_NOT_FOUND", message: "User not found"},
		{name: "inactive account", err: ErrAccountNotActive, headers: map[string]string{"accept-language": "en"}, status: http.StatusConflict, code: "CONFLICT", message: "User account is not active."},
		{name: "wallet denied", err: ErrWalletDenied, headers: map[string]string{"accept-language": "en"}, status: http.StatusForbidden, code: "FORBIDDEN", message: "You don''t have access to this wallet."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			apiError, matched, err := AuthorizationError(test.err, test.headers)
			if err != nil || !matched {
				t.Fatalf("AuthorizationError() = %v, %t, %v", apiError, matched, err)
			}
			if apiError.StatusCode() != test.status {
				t.Fatalf("status = %d, want %d", apiError.StatusCode(), test.status)
			}
			response, err := ErrorResponse(apiError, "/wallets")
			if err != nil {
				t.Fatalf("ErrorResponse() error = %v", err)
			}
			var envelope Envelope
			if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if envelope.Code != test.code || envelope.Message != test.message {
				t.Fatalf("error envelope = %#v", envelope)
			}
		})
	}
}
