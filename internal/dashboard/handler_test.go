package dashboard

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type handlerService struct{ memberErr error }

func (service handlerService) ResolveUser(context.Context, string, authz.ReadOperation) (string, error) {
	return "user-1", nil
}

func (service handlerService) RequireWalletMember(context.Context, string, string) error {
	return service.memberErr
}

func (handlerService) Balance(context.Context, string, *string) (Balance, error) {
	return Balance{Total: "100", MonthIncome: "10", MonthExpenses: "5"}, nil
}

func (handlerService) Averages(context.Context, string) (Averages, error) {
	return Averages{}, nil
}

func (handlerService) RecentActivity(context.Context, string, RecentFilter) ([]RecentActivity, error) {
	return []RecentActivity{}, nil
}

func (handlerService) BudgetsHealth(context.Context, string) ([]BudgetHealth, error) {
	return []BudgetHealth{}, nil
}

func TestHandlerUsesDispatcherAndMapsErrors(t *testing.T) {
	tests := []struct {
		name       string
		request    events.APIGatewayV2HTTPRequest
		service    handlerService
		wantStatus int
		wantCode   string
	}{
		{
			name: "missing claims returns unauthorized",
			request: dashboardRequest(http.MethodGet, "GET /api/v1/dashboard/averages",
				"/api/v1/dashboard/averages", "", false),
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED",
		},
		{
			name: "wallet membership denial keeps wallet access code",
			request: dashboardRequest(http.MethodGet, "GET /api/v1/dashboard/balance",
				"/api/v1/dashboard/balance", "walletId=00000000-0000-4000-8000-000000000201", true),
			service:    handlerService{memberErr: authz.ErrWalletMembership},
			wantStatus: http.StatusForbidden, wantCode: "WALLET_ACCESS_DENIED",
		},
		{
			name: "successful route wraps domain data",
			request: dashboardRequest(http.MethodGet, "GET /api/v1/dashboard/balance",
				"/api/v1/dashboard/balance", "", true),
			wantStatus: http.StatusOK,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(test.service, nil)
			response, err := handler.Handle(context.Background(), test.request)
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if response.StatusCode != test.wantStatus {
				t.Fatalf("Handle() status = %d, want %d; body=%s", response.StatusCode, test.wantStatus, response.Body)
			}
			var envelope httpx.Envelope
			if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if test.wantCode != "" && envelope.Code != test.wantCode {
				t.Fatalf("response code = %q, want %q", envelope.Code, test.wantCode)
			}
		})
	}
}

func dashboardRequest(method, routeKey, path, query string, withClaims bool) events.APIGatewayV2HTTPRequest {
	request := events.APIGatewayV2HTTPRequest{
		RawPath: path, RawQueryString: query,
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
