package apigw

import (
	"net/url"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
)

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
		RouteKey:        event.RequestContext.RouteKey,
		Path:            path,
		DomainName:      event.RequestContext.DomainName,
		PathParameters:  event.PathParameters,
		Query:           query,
		Headers:         event.Headers,
		event:           event,
		queryErr:        queryErr,
	}
}

func (request Request) QueryValues() (url.Values, error) {
	return request.Query, request.queryErr
}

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
