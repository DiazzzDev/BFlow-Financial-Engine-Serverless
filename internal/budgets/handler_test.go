package budgets

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

func TestHandlerListsBudgets(t *testing.T) {
	repository := &fakeRepository{rows: []Row{{ID: "budget-1", Amount: "10.00", LastAlertStatus: "OK"}}}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) { return "user-id", nil },
		func(context.Context, string, string) error { return nil },
	)
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), budgetRequest("GET /api/v1/budgets", "/api/v1/budgets", "page=1&size=5", nil))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || !repository.listCalled {
		t.Fatalf("Handle() status=%d list called=%t; want 200 and list", response.StatusCode, repository.listCalled)
	}
	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			Number        int   `json:"number"`
			TotalElements int64 `json:"totalElements"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !envelope.Success || envelope.Data.Number != 1 || envelope.Data.TotalElements != 1 {
		t.Fatalf("response = %+v", envelope)
	}
}

func TestHandlerMapsInvalidFilterAndWalletDenial(t *testing.T) {
	tests := []struct {
		name       string
		request    events.APIGatewayV2HTTPRequest
		resolveErr error
		memberErr  error
		wantStatus int
		wantCode   string
	}{
		{name: "invalid enum", request: budgetRequest("GET /api/v1/budgets", "/api/v1/budgets", "status=paused", nil), wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "wallet access denied", request: budgetRequest("GET /api/v1/budgets/wallet/{walletId}", "/api/v1/budgets/wallet/00000000-0000-4000-8000-000000000202", "", map[string]string{"walletId": "00000000-0000-4000-8000-000000000202"}), memberErr: authz.ErrWalletMembership, wantStatus: http.StatusForbidden, wantCode: "WALLET_ACCESS_DENIED"},
		{name: "inactive account", request: budgetRequest("GET /api/v1/budgets", "/api/v1/budgets", "", nil), resolveErr: authz.ErrAccountNotActive, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			service := NewService(repository,
				func(context.Context, string, authz.ReadOperation) (string, error) { return "user-id", test.resolveErr },
				func(context.Context, string, string) error { return test.memberErr },
			)
			response, err := NewHandler(service, nil).Handle(context.Background(), test.request)
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			var envelope map[string]any
			if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if response.StatusCode != test.wantStatus || envelope["code"] != test.wantCode {
				t.Fatalf("response status=%d envelope=%v; want %d/%s", response.StatusCode, envelope, test.wantStatus, test.wantCode)
			}
			if repository.listCalled || repository.budgetCalled || repository.activityCalled {
				t.Fatal("read repository called after request error")
			}
		})
	}
}

func TestHandlerDispatchOrderAndUnknownRoute(t *testing.T) {
	handler := NewHandler(nil, nil)
	tests := []struct {
		name   string
		method string
		route  string
		claims bool
		want   int
	}{
		{name: "method", method: http.MethodPost, want: http.StatusMethodNotAllowed},
		{name: "claims before route", method: http.MethodGet, route: "GET /bad", want: http.StatusUnauthorized},
		{name: "unknown route", method: http.MethodGet, route: "GET /bad", claims: true, want: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := events.APIGatewayV2HTTPRequest{
				RawPath: "/api/v1/budgets",
				RequestContext: events.APIGatewayV2HTTPRequestContext{
					RouteKey: test.route,
					HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: test.method},
				},
			}
			if test.claims {
				request.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
					JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "subject", "token_use": "access"}},
				}
			}
			response, err := handler.Handle(context.Background(), request)
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if response.StatusCode != test.want {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.want)
			}
		})
	}
}

func budgetRequest(route, path, query string, parameters map[string]string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath: path, RawQueryString: query, PathParameters: parameters,
		Headers: map[string]string{"accept-language": "en"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: route,
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet, Path: path},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "subject", "token_use": "access"}},
			},
		},
	}
}
