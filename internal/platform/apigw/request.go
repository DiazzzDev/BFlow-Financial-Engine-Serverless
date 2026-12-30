package apigw

import (
	"net/url"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
)

// Request is the normalized API Gateway HTTP request.
type Request struct {
	Method          string
	Body            string
	IsBase64Encoded bool
	RouteKey        string
	Path            string
	DomainName      string
	PathParameters  map[string]string
	Query           url.Values
	Headers         map[string]string

	event    events.APIGatewayV2HTTPRequest
	queryErr error
}

// Normalize maps API Gateway fields and headers to the shared request shape.
func Normalize(event events.APIGatewayV2HTTPRequest) Request {
	path := event.RawPath
	if path == "" {
		path = event.RequestContext.HTTP.Path
	}
	if path == "" {
		path = "/"
	}

	query, queryErr := parseQuery(event)
	return Request{
		Method:          event.RequestContext.HTTP.Method,
		Body:            event.Body,
		IsBase64Encoded: event.IsBase64Encoded,
		RouteKey:        normalizeRouteKey(event.RequestContext.RouteKey),
		Path:            path,
		DomainName:      event.RequestContext.DomainName,
		PathParameters:  event.PathParameters,
		Query:           query,
		Headers:         event.Headers,
		event:           event,
		queryErr:        queryErr,
	}
}

// SessionCookiePath returns the API version prefix used for session cookies.
func (request Request) SessionCookiePath() string {
	if strings.HasPrefix(request.Path, "/api/v1/") {
		return "/api/v1"
	}
	if strings.HasPrefix(request.Path, "/api/v2/") {
		return "/api/v2"
	}
	return ""
}

func normalizeRouteKey(routeKey string) string {
	method, path, ok := strings.Cut(routeKey, " ")
	if !ok {
		return routeKey
	}
	if strings.HasPrefix(path, "/api/v2/") {
		path = "/api/v1/" + strings.TrimPrefix(path, "/api/v2/")
	}
	if path == "/api/v1/transfers" || strings.HasPrefix(path, "/api/v1/transfers/") {
		path = "/api/v1/tranfers" + strings.TrimPrefix(path, "/api/v1/transfers")
	}
	return method + " " + path
}

// QueryValues decodes the normalized query-string parameters.
func (request Request) QueryValues() (url.Values, error) {
	return request.Query, request.queryErr
}

// CognitoClaims extracts the validated Cognito claims from the request.
func (request Request) CognitoClaims() (claims.Cognito, error) {
	return claims.FromHTTPAPI(request.event)
}

func parseQuery(event events.APIGatewayV2HTTPRequest) (url.Values, error) {
	if event.RawQueryString != "" {
		return url.ParseQuery(event.RawQueryString)
	}
	values := make(url.Values, len(event.QueryStringParameters))
	for key, value := range event.QueryStringParameters {
		values.Set(key, value)
	}
	return values, nil
}
