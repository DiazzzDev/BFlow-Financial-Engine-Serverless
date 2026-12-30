package apigw

import (
	"context"
	"errors"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func TestDispatcherValidatesMethodClaimsRouteAndRunsEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		routeKey   string
		withClaims bool
		wantStatus int
	}{
		{name: "method before claims", method: http.MethodPost, wantStatus: http.StatusMethodNotAllowed},
		{name: "route method must match request", method: http.MethodGet, routeKey: "POST /items", withClaims: true, wantStatus: http.StatusMethodNotAllowed},
		{name: "claims before route", method: http.MethodGet, routeKey: "GET /missing", wantStatus: http.StatusUnauthorized},
		{name: "route after claims", method: http.MethodGet, routeKey: "GET /missing", withClaims: true, wantStatus: http.StatusNotFound},
		{name: "endpoint", method: http.MethodGet, routeKey: "GET /items", withClaims: true, wantStatus: http.StatusOK},
	}
	called := false
	dispatcher := Dispatcher{
		Domain: "test",
		Routes: map[string]Route{
			"GET /items": {
				MessageKey: "category.retrieved",
				Handle: func(context.Context, Request, Identity) (any, error) {
					called = true
					return []string{"food"}, nil
				},
			},
			"POST /items": {MessageKey: "category.created", Handle: func(context.Context, Request, Identity) (any, error) { return nil, nil }},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called = false
			request := dispatcherTestRequest(test.method, test.routeKey, test.withClaims)
			response, err := dispatcher.Handle(context.Background(), request)
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if response.StatusCode != test.wantStatus {
				t.Fatalf("Handle() status = %d, want %d", response.StatusCode, test.wantStatus)
			}
			if called != (test.wantStatus == http.StatusOK) {
				t.Fatalf("endpoint called = %t for status %d", called, response.StatusCode)
			}
		})
	}
}

func TestDispatcherUsesOneHandlerForVersionAliases(t *testing.T) {
	calls := 0
	dispatcher := Dispatcher{Routes: map[string]Route{
		"POST /api/v1/tranfers": {Handle: func(_ context.Context, request Request, _ Identity) (any, error) {
			calls++
			return RawResponse{StatusCode: http.StatusOK, Body: `{"path":"` + request.Path + `"}`}, nil
		}},
	}}
	for _, test := range []struct{ path, routeKey string }{
		{"/api/v1/tranfers", "POST /api/v1/tranfers"},
		{"/api/v2/transfers", "POST /api/v2/transfers"},
	} {
		event := dispatcherTestRequest(http.MethodPost, test.routeKey, true)
		event.RawPath = test.path
		response, err := dispatcher.Handle(context.Background(), event)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("Handle(%s) status=%d error=%v", test.path, response.StatusCode, err)
		}
	}
	if calls != 2 {
		t.Fatalf("shared handler calls = %d, want 2", calls)
	}
}

func TestDispatcherRunsRouteMiddlewareAndMapsTypedErrors(t *testing.T) {
	middlewareRan := false
	failure := errors.New("request is invalid")
	dispatcher := Dispatcher{
		Domain: "test",
		Routes: map[string]Route{
			"GET /items": {
				MessageKey: "category.retrieved",
				Middleware: []Middleware{func(_ context.Context, _ Request, identity Identity) (Identity, error) {
					middlewareRan = true
					return identity, nil
				}},
				Handle: func(context.Context, Request, Identity) (any, error) {
					return nil, failure
				},
				MapError: func(err error) error { return httpx.BadRequestError(err) },
			},
		},
	}
	response, err := dispatcher.Handle(context.Background(), dispatcherTestRequest(http.MethodGet, "GET /items", true))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if !middlewareRan || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("middleware ran=%t status=%d", middlewareRan, response.StatusCode)
	}
	var envelope httpx.Envelope
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode response envelope: %v", err)
	}
	if envelope.Code != "BAD_REQUEST" || envelope.Message != "Bad request" {
		t.Fatalf("error envelope = %#v", envelope)
	}
}

func TestDispatcherAfterResponseReceivesMappedStatusAndIdentity(t *testing.T) {
	called := false
	dispatcher := Dispatcher{Routes: map[string]Route{
		"POST /items": {
			Middleware: []Middleware{
				func(_ context.Context, _ Request, identity Identity) (Identity, error) {
					identity.UserID = "resolved-user"
					return identity, nil
				},
				func(_ context.Context, _ Request, identity Identity) (Identity, error) {
					return identity, &ValidationError{Message: "invalid write"}
				},
			},
			MapError: func(err error) error { return httpx.BadRequestError(err) },
			After: func(_ context.Context, request Request, identity Identity, status int) error {
				called = true
				if request.Method != http.MethodPost || identity.UserID != "resolved-user" || status != http.StatusBadRequest {
					t.Fatalf("after received method=%s user=%s status=%d", request.Method, identity.UserID, status)
				}
				return nil
			},
		},
	}}
	event := dispatcherTestRequest(http.MethodPost, "POST /items", true)
	response, err := dispatcher.Handle(context.Background(), event)
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if !called || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("after called=%t status=%d", called, response.StatusCode)
	}
}

func TestDispatcherPreservesRawResponseHeaders(t *testing.T) {
	dispatcher := Dispatcher{Routes: map[string]Route{
		"POST /items": {Handle: func(context.Context, Request, Identity) (any, error) {
			return RawResponse{StatusCode: http.StatusCreated, Body: `{"id":"item"}`, Headers: map[string]string{"location": "/items/item"}}, nil
		}},
	}}
	response, err := dispatcher.Handle(context.Background(), dispatcherTestRequest(http.MethodPost, "POST /items", true))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated || response.Headers["location"] != "/items/item" {
		t.Fatalf("raw response=(%d,%v)", response.StatusCode, response.Headers)
	}
}

func TestDispatcherPreservesBase64RawResponse(t *testing.T) {
	dispatcher := Dispatcher{Domain: "binary", Routes: map[string]Route{
		"GET /image": {Public: true, Handle: func(context.Context, Request, Identity) (any, error) {
			return RawResponse{StatusCode: http.StatusOK, Body: "aW1hZ2U=", IsBase64Encoded: true, Headers: map[string]string{"content-type": "image/png"}}, nil
		}},
	}}
	event := dispatcherTestRequest(http.MethodGet, "GET /image", false)
	event.RawPath = "/image"
	response, err := dispatcher.Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusOK || !response.IsBase64Encoded || response.Body != "aW1hZ2U=" || response.Headers["content-type"] != "image/png" {
		t.Fatalf("binary response = %+v, err=%v", response, err)
	}
}

func dispatcherTestRequest(method, routeKey string, withClaims bool) events.APIGatewayV2HTTPRequest {
	request := events.APIGatewayV2HTTPRequest{
		RawPath: "/items",
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: routeKey,
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method},
		},
	}
	if withClaims {
		request.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
			JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "subject-1", "token_use": "access"},
			},
		}
	}
	return request
}
