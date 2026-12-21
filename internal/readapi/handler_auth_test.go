package readapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func TestHandleMapsMissingAuthorizerToUnauthorized(t *testing.T) {
	handler := NewHandler(nil, TransactionsDomain, nil)
	result, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		RawPath: "/api/v1/transactions",
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "GET /api/v1/transactions",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet},
		},
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if result.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Handle() status = %d, want %d", result.StatusCode, http.StatusUnauthorized)
	}
	var envelope httpx.Envelope
	if err := json.Unmarshal([]byte(result.Body), &envelope); err != nil {
		t.Fatalf("decode response envelope: %v", err)
	}
	if envelope.Code != "UNAUTHORIZED" {
		t.Fatalf("response code = %q, want UNAUTHORIZED", envelope.Code)
	}
}

func TestHandleDispatchesUsingRouteKey(t *testing.T) {
	handler := NewHandler(nil, TransactionsDomain, nil)
	result, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		RawPath: "/api/v1/transactions",
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "GET /api/v1/not-configured",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
					Claims: map[string]string{"sub": "subject-1", "token_use": "access"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if result.StatusCode != http.StatusNotFound {
		t.Fatalf("Handle() status = %d, want %d", result.StatusCode, http.StatusNotFound)
	}
}

func TestHandleChecksMethodBeforeReadingAuthorizer(t *testing.T) {
	handler := NewHandler(nil, TransactionsDomain, nil)
	result, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodPost},
		},
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if result.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("Handle() status = %d, want %d", result.StatusCode, http.StatusMethodNotAllowed)
	}
}
