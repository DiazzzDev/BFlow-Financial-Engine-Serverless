package apigw

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Endpoint handles a normalized API Gateway request.
type Endpoint func(context.Context, Request, Identity) (any, error)

// ErrorMapper maps a domain error to its transport error.
type ErrorMapper func(error) error

// AfterResponse runs after a route has produced a response.
type AfterResponse func(context.Context, Request, Identity, int) error

// Route configures one API Gateway method and path.
type Route struct {
	Middleware          []Middleware
	MessageKey          string
	StatusCode          int
	NoContentStatusCode int
	ResponsePath        string
	NoContent           bool
	Public              bool
	Handle              Endpoint
	MapError            ErrorMapper
	After               AfterResponse
}

// RawResponse carries an already encoded response when an endpoint must
// persist and replay the exact status and body used by its upstream contract.
type RawResponse struct {
	StatusCode      int
	Body            string
	Headers         map[string]string
	IsBase64Encoded bool
	SkipAfter       bool
}

// Dispatcher normalizes, authorizes, and routes API Gateway requests.
type Dispatcher struct {
	Domain string
	Logger *slog.Logger
	Routes map[string]Route
}

// Handle dispatches one API Gateway request to its configured route.
func (dispatcher Dispatcher) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	request := Normalize(event)
	route, exists := dispatcher.Routes[request.RouteKey]
	if !dispatcher.methodAllowed(request, route, exists) {
		return dispatcher.errorResponse(request, httpx.NewAPIError(http.StatusMethodNotAllowed, "", "Method not allowed", nil))
	}
	identity, err := dispatcher.authenticate(ctx, request, route, exists)
	if err != nil {
		return dispatcher.errorResponse(request, err)
	}
	if !exists {
		return dispatcher.errorResponse(request, httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Endpoint not found", nil))
	}
	identity, err = Chain(route.Middleware...)(ctx, request, identity)
	if err != nil {
		response, responseErr := dispatcher.routeError(request, route, err)
		return dispatcher.afterResponse(ctx, request, identity, route, response, responseErr)
	}
	data, err := route.Handle(ctx, request, identity)
	if err != nil {
		response, responseErr := dispatcher.routeError(request, route, err)
		return dispatcher.afterResponse(ctx, request, identity, route, response, responseErr)
	}
	response, skipAfter, err := dispatcher.successResponse(request, route, data)
	if err != nil {
		return response, err
	}
	if skipAfter {
		return response, nil
	}
	return dispatcher.afterResponse(ctx, request, identity, route, response, nil)
}

func (dispatcher Dispatcher) methodAllowed(request Request, route Route, exists bool) bool {
	return (exists || request.Method == http.MethodGet) &&
		(!exists || strings.HasPrefix(request.RouteKey, request.Method+" "))
}

func (dispatcher Dispatcher) authenticate(ctx context.Context, request Request, route Route, exists bool) (Identity, error) {
	identity := Identity{}
	if exists && route.Public {
		return identity, nil
	}
	identity, err := RequireClaims()(ctx, request, identity)
	if err != nil {
		return Identity{}, httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", err)
	}
	return identity, nil
}

func (dispatcher Dispatcher) successResponse(request Request, route Route, data any) (events.APIGatewayV2HTTPResponse, bool, error) {
	if raw, ok := data.(RawResponse); ok {
		headers := map[string]string{"content-type": "application/json"}
		for name, value := range raw.Headers {
			headers[name] = value
		}
		return events.APIGatewayV2HTTPResponse{StatusCode: raw.StatusCode, Body: raw.Body, Headers: headers, IsBase64Encoded: raw.IsBase64Encoded}, raw.SkipAfter, nil
	}
	if route.NoContent {
		status := route.NoContentStatusCode
		if status == 0 {
			status = http.StatusNoContent
		}
		return events.APIGatewayV2HTTPResponse{StatusCode: status}, false, nil
	}
	message, err := i18n.Message(route.MessageKey, i18n.Language(request.Headers))
	if err != nil {
		response, responseErr := dispatcher.errorResponse(request, httpx.InternalError("resolve localized response message", err))
		return response, true, responseErr
	}
	status := route.StatusCode
	if status == 0 {
		status = http.StatusOK
	}
	path := request.Path
	if route.ResponsePath != "" {
		path = route.ResponsePath
	}
	response, err := httpx.JSON(status, httpx.Success(message, data, path))
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, false, fmt.Errorf("marshal %s success response: %w", dispatcher.Domain, err)
	}
	return response, false, nil
}

func (dispatcher Dispatcher) afterResponse(ctx context.Context, request Request, identity Identity, route Route, response events.APIGatewayV2HTTPResponse, responseErr error) (events.APIGatewayV2HTTPResponse, error) {
	if responseErr != nil || route.After == nil {
		return response, responseErr
	}
	if err := route.After(ctx, request, identity, response.StatusCode); err != nil {
		return dispatcher.errorResponse(request, httpx.InternalError("record API request completion", err))
	}
	return response, nil
}

func (dispatcher Dispatcher) routeError(request Request, route Route, err error) (events.APIGatewayV2HTTPResponse, error) {
	if route.MapError != nil {
		err = route.MapError(err)
	}
	var apiError *httpx.APIError
	if !errors.As(err, &apiError) {
		var matched bool
		var mappingErr error
		apiError, matched, mappingErr = httpx.AuthorizationError(err, request.Headers)
		if mappingErr != nil {
			err = httpx.InternalError("resolve localized authorization message", mappingErr)
		} else if !matched {
			err = httpx.InternalError("handle "+dispatcher.Domain+" request", err)
		} else {
			err = apiError
		}
	}
	return dispatcher.errorResponse(request, err)
}

func (dispatcher Dispatcher) errorResponse(request Request, err error) (events.APIGatewayV2HTTPResponse, error) {
	var apiError *httpx.APIError
	if errors.As(err, &apiError) && apiError != nil {
		switch apiError.StatusCode() {
		case http.StatusBadRequest:
			dispatcher.logger().Warn("invalid API request", "domain", dispatcher.Domain, "path", request.Path, "error", err)
		case http.StatusInternalServerError:
			dispatcher.logger().Error("API request failed", "domain", dispatcher.Domain, "operation", apiError.Operation(), "path", request.Path, "error", err)
		}
	}
	response, responseErr := httpx.ErrorResponse(err, request.Path)
	if responseErr != nil {
		return events.APIGatewayV2HTTPResponse{}, fmt.Errorf("map %s API error: %w", dispatcher.Domain, responseErr)
	}
	return response, nil
}

func (dispatcher Dispatcher) logger() *slog.Logger {
	if dispatcher.Logger != nil {
		return dispatcher.Logger
	}
	return slog.Default()
}
