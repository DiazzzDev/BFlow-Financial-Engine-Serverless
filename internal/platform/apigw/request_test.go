package apigw

import (
	"net/url"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestNormalizeExtractsAPIRequestFieldsAndClaims(t *testing.T) {
	event := events.APIGatewayV2HTTPRequest{
		RawPath:        "/api/v1/wallets/wallet-1/expenses",
		RawQueryString: "page=2&sort=date%2Cdesc",
		PathParameters: map[string]string{"walletId": "wallet-1"},
		Headers:        map[string]string{"Accept-Language": "en"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "GET /api/v1/wallets/{walletId}/expenses",
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{
				Method: "GET",
				Path:   "/api/v1/wallets/wallet-1/expenses",
			},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
					Claims: map[string]string{"sub": "user-1", "token_use": "access"},
				},
			},
		},
	}

	request := Normalize(event)
	if request.Method != "GET" || request.RouteKey != event.RequestContext.RouteKey {
		t.Fatalf("normalized route = %q %q", request.Method, request.RouteKey)
	}
	if request.Path != event.RawPath || request.PathParameters["walletId"] != "wallet-1" {
		t.Fatalf("normalized path = %q, parameters = %#v", request.Path, request.PathParameters)
	}
	if request.Headers["Accept-Language"] != "en" {
		t.Fatalf("normalized headers = %#v", request.Headers)
	}
	cognito, err := request.CognitoClaims()
	if err != nil {
		t.Fatalf("CognitoClaims() error = %v", err)
	}
	if cognito.Subject != "user-1" {
		t.Fatalf("normalized subject = %q", cognito.Subject)
	}
	query, err := request.QueryValues()
	if err != nil {
		t.Fatalf("QueryValues() error = %v", err)
	}
	if query.Get("page") != "2" || query.Get("sort") != "date,desc" {
		t.Fatalf("normalized query = %#v", query)
	}
}

func TestNormalizeUsesPathAndQueryFallbacks(t *testing.T) {
	event := events.APIGatewayV2HTTPRequest{
		QueryStringParameters: map[string]string{"page": "1"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Path: "/fallback"},
		},
	}
	request := Normalize(event)
	if request.Path != "/fallback" {
		t.Fatalf("normalized path = %q, want /fallback", request.Path)
	}
	query, err := request.QueryValues()
	if err != nil {
		t.Fatalf("QueryValues() error = %v", err)
	}
	if query.Get("page") != "1" {
		t.Fatalf("normalized query = %#v", query)
	}

	request = Normalize(events.APIGatewayV2HTTPRequest{})
	if request.Path != "/" {
		t.Fatalf("empty path = %q, want /", request.Path)
	}
}

func TestNormalizePreservesQueryAndClaimsErrorsForLazyHandling(t *testing.T) {
	request := Normalize(events.APIGatewayV2HTTPRequest{
		RawQueryString: "page=%ZZ",
	})
	if _, err := request.QueryValues(); err == nil {
		t.Fatal("QueryValues() should report malformed raw query")
	}
	request = Normalize(events.APIGatewayV2HTTPRequest{
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{},
			},
		},
	})
	if _, err := request.CognitoClaims(); err == nil {
		t.Fatal("CognitoClaims() should report missing claims")
	}
}

func TestNormalizeUsesQueryParametersWhenRawQueryIsEmpty(t *testing.T) {
	request := Normalize(events.APIGatewayV2HTTPRequest{
		QueryStringParameters: map[string]string{"page": "2", "sort": "name,asc"},
	})
	values, err := request.QueryValues()
	if err != nil {
		t.Fatalf("QueryValues() error = %v", err)
	}
	if want := (url.Values{"page": {"2"}, "sort": {"name,asc"}}); values.Encode() != want.Encode() {
		t.Fatalf("query values = %#v, want %#v", values, want)
	}
}

func TestNormalizeVersionedRoutesAndSessionCookiePath(t *testing.T) {
	tests := []struct {
		path, routeKey, wantRoute, wantCookiePath string
	}{
		{"/api/v1/categories", "GET /api/v1/categories", "GET /api/v1/categories", "/api/v1"},
		{"/api/v2/categories", "GET /api/v2/categories", "GET /api/v1/categories", "/api/v2"},
		{"/api/v1/auth/session", "POST /api/v1/auth/session", "POST /api/v1/auth/session", "/api/v1"},
		{"/api/v2/auth/session", "POST /api/v2/auth/session", "POST /api/v1/auth/session", "/api/v2"},
		{"/api/v2/transfers", "POST /api/v2/transfers", "POST /api/v1/tranfers", "/api/v2"},
		{"/api/v2/transfers/transfer-1", "GET /api/v2/transfers/{id}", "GET /api/v1/tranfers/{id}", "/api/v2"},
		{"/health", "GET /health", "GET /health", ""},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := Normalize(events.APIGatewayV2HTTPRequest{
				RawPath: test.path,
				RequestContext: events.APIGatewayV2HTTPRequestContext{
					RouteKey: test.routeKey,
				},
			})
			if request.RouteKey != test.wantRoute || request.SessionCookiePath() != test.wantCookiePath {
				t.Fatalf("route=%q cookie path=%q", request.RouteKey, request.SessionCookiePath())
			}
		})
	}
}
