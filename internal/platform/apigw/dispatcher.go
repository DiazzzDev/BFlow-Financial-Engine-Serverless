package apigw

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type Endpoint func(context.Context, Request, Identity) (any, error)
type ErrorMapper func(error) error

type Route struct {
	Middleware []Middleware
	MessageKey string
	Handle     Endpoint
	MapError   ErrorMapper
}

type Dispatcher struct {
	Domain string
	Logger *slog.Logger
	Routes map[string]Route
}

func (dispatcher Dispatcher) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	request := Normalize(event)
	if request.Method != http.MethodGet {
		return dispatcher.errorResponse(request, httpx.NewAPIError(http.StatusMethodNotAllowed, "", "Method not allowed", nil))
	}
	identity, err := RequireClaims()(ctx, request, Identity{})
	if err != nil {
		return dispatcher.errorResponse(request, httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", err))
	}
	route, exists := dispatcher.Routes[request.RouteKey]
	if !exists {
		return dispatcher.errorResponse(request, httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Endpoint not found", nil))
	}
	identity, err = Chain(route.Middleware...)(ctx, request, identity)
	if err != nil {
		return dispatcher.routeError(request, route, err)
	}
	data, err := route.Handle(ctx, request, identity)
	if err != nil {
		return dispatcher.routeError(request, route, err)
	}
	message, err := i18n.Message(route.MessageKey, i18n.Language(request.Headers))
	if err != nil {
		return dispatcher.errorResponse(request, httpx.InternalError("resolve localized response message", err))
	}
	response, err := httpx.JSON(http.StatusOK, httpx.Success(message, data, request.Path))
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, fmt.Errorf("marshal %s success response: %w", dispatcher.Domain, err)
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
			dispatcher.logger().Warn("invalid read API request", "domain", dispatcher.Domain, "path", request.Path, "error", err)
		case http.StatusInternalServerError:
			dispatcher.logger().Error("read API request failed", "domain", dispatcher.Domain, "operation", apiError.Operation(), "path", request.Path, "error", err)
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
