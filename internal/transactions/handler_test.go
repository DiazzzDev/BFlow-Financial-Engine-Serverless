package transactions

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

func TestHandlerListsParsedGlobalRequest(t *testing.T) {
	repository := &fakeRepository{result: Page{Total: 3}}
	var operation authz.ReadOperation
	service := NewService(repository,
		func(_ context.Context, _ string, current authz.ReadOperation) (string, error) {
			operation = current
			return "user-id", nil
		},
		func(context.Context, string, string) error { return nil },
	)
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), transactionRequest(
		"GET /api/v1/transactions", "/api/v1/transactions", "type=income&page=2&size=5", nil,
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Handle() status = %d, want 200: %s", response.StatusCode, response.Body)
	}
	if operation != authz.TransactionsGlobal || !repository.called || !repository.request.Global ||
		repository.request.UserID != "user-id" || repository.request.Page.Number != 2 || repository.request.Page.Size != 5 ||
		repository.request.Filters.Type == nil || *repository.request.Filters.Type != "INCOME" {
		t.Fatalf("request was not parsed and delegated correctly: operation=%q request=%+v called=%t",
			operation, repository.request, repository.called)
	}
}

func TestHandlerMapsInvalidFilterToBadRequest(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) { return "user-id", nil },
		func(context.Context, string, string) error { return nil },
	)
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), transactionRequest(
		"GET /api/v1/transactions", "/api/v1/transactions", "type=refund", nil,
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusBadRequest || repository.called {
		t.Fatalf("Handle() status=%d repository called=%t, want 400 and no query", response.StatusCode, repository.called)
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if envelope["code"] != "BAD_REQUEST" {
		t.Fatalf("response code = %v, want BAD_REQUEST", envelope["code"])
	}
}

func TestHandlerMapsInactiveAccountToConflict(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) {
			return "", authz.ErrAccountNotActive
		},
		func(context.Context, string, string) error { return nil },
	)
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), transactionRequest(
		"GET /api/v1/transactions", "/api/v1/transactions", "", nil,
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusConflict || repository.called {
		t.Fatalf("Handle() status=%d repository called=%t, want 409 and no query", response.StatusCode, repository.called)
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if envelope["code"] != "CONFLICT" {
		t.Fatalf("response code = %v, want CONFLICT", envelope["code"])
	}
}

func TestHandlerMapsWalletMembershipFailure(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) { return "user-id", nil },
		func(context.Context, string, string) error { return authz.ErrWalletMembership },
	)
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), transactionRequest(
		"GET /api/v1/wallets/{walletId}/transactions",
		"/api/v1/wallets/00000000-0000-4000-8000-000000000299/transactions", "",
		map[string]string{"walletId": "00000000-0000-4000-8000-000000000299"},
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusForbidden || repository.called {
		t.Fatalf("Handle() status=%d repository called=%t, want 403 and no query", response.StatusCode, repository.called)
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if envelope["code"] != "FORBIDDEN" || envelope["message"] != "User does not have access to this wallet" {
		t.Fatalf("access error envelope = %v", envelope)
	}
}

func TestHandlerDispatchesMethodClaimsAndRouteInOrder(t *testing.T) {
	handler := NewHandler(nil, nil)
	tests := []struct {
		name       string
		method     string
		routeKey   string
		withClaims bool
		wantStatus int
	}{
		{name: "method first", method: http.MethodPost, wantStatus: http.StatusMethodNotAllowed},
		{name: "claims before route", method: http.MethodGet, routeKey: "GET /unknown", wantStatus: http.StatusUnauthorized},
		{name: "route after claims", method: http.MethodGet, routeKey: "GET /unknown", withClaims: true, wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := events.APIGatewayV2HTTPRequest{
				RawPath: "/api/v1/transactions",
				RequestContext: events.APIGatewayV2HTTPRequestContext{
					RouteKey: test.routeKey,
					HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: test.method},
				},
			}
			if test.withClaims {
				request.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
					JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
						Claims: map[string]string{"sub": "subject-1", "token_use": "access"},
					},
				}
			}
			response, err := handler.Handle(context.Background(), request)
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if response.StatusCode != test.wantStatus {
				t.Fatalf("Handle() status = %d, want %d", response.StatusCode, test.wantStatus)
			}
		})
	}
}

func transactionRequest(routeKey, path, query string, parameters map[string]string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath:        path,
		RawQueryString: query,
		PathParameters: parameters,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: routeKey,
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
					Claims: map[string]string{"sub": "subject-1", "token_use": "access"},
				},
			},
		},
	}
}
