package notifications

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestHandleValidatesMethodAndClaimsBeforeRoute(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		routeKey   string
		withClaims bool
		wantStatus int
	}{
		{name: "method before claims", method: http.MethodPost, wantStatus: http.StatusMethodNotAllowed},
		{name: "claims before route", method: http.MethodGet, routeKey: "GET /unknown", wantStatus: http.StatusUnauthorized},
		{name: "route after claims", method: http.MethodGet, routeKey: "GET /unknown", withClaims: true, wantStatus: http.StatusNotFound},
	}

	handler := NewHandler(nil, nil)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := events.APIGatewayV2HTTPRequest{
				RawPath: "/api/v1/notifications",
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
