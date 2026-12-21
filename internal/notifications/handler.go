package notifications

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type Handler struct {
	service Service
	logger  *slog.Logger
}

func NewHandler(service Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	request := apigw.Normalize(event)
	identity, err := apigw.Chain(
		apigw.RequireMethod(http.MethodGet),
		apigw.RequireClaims(),
	)(ctx, request, apigw.Identity{})
	if err != nil {
		if errors.Is(err, apigw.ErrMethodNotAllowed) {
			return httpx.JSON(http.StatusMethodNotAllowed, httpx.Failure("Method not allowed", request.Path, ""))
		}
		return httpx.JSON(http.StatusUnauthorized, httpx.Failure("Unauthorized", request.Path, "UNAUTHORIZED"))
	}

	route, exists := routes[request.RouteKey]
	if !exists {
		return httpx.JSON(http.StatusNotFound, httpx.Failure("Endpoint not found", request.Path, "RESOURCE_NOT_FOUND"))
	}
	return route(handler, ctx, request, identity)
}

func (handler *Handler) list(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	items, err := handler.service.List(ctx, identity.Cognito.Subject)
	if err != nil {
		return handler.serviceError(request.Path, request.Headers, "list user notifications", err)
	}
	return handler.success(request.Path, request.Headers, "notification.list.retrieved", items)
}

func (handler *Handler) unreadCount(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	count, err := handler.service.UnreadCount(ctx, identity.Cognito.Subject)
	if err != nil {
		return handler.serviceError(request.Path, request.Headers, "count unread notifications", err)
	}
	return handler.success(request.Path, request.Headers, "notification.unreadCount.retrieved", count)
}

func (handler *Handler) success(path string, headers map[string]string, key string, data any) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return handler.internalError(path, "resolve localized response message", err)
	}
	return httpx.JSON(http.StatusOK, httpx.Success(message, data, path))
}

func (handler *Handler) serviceError(path string, headers map[string]string, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	if errors.Is(err, authz.ErrUserNotFound) {
		return httpx.JSON(http.StatusNotFound, httpx.Failure("User not found", path, "RESOURCE_NOT_FOUND"))
	}
	if errors.Is(err, authz.ErrAccountNotActive) {
		message, messageErr := i18n.Message("user.accountNotActive", i18n.Language(headers))
		if messageErr != nil {
			return handler.internalError(path, "resolve localized authorization message", messageErr)
		}
		return httpx.JSON(http.StatusConflict, httpx.Failure(message, path, "CONFLICT"))
	}
	var repositoryErr *repositoryError
	if errors.As(err, &repositoryErr) {
		operation = repositoryErr.operation
	}
	return handler.internalError(path, operation, err)
}

func (handler *Handler) internalError(path, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	handler.logger.Error("read API request failed", "domain", "notifications", "operation", operation, "path", path, "error", err)
	return httpx.JSON(http.StatusInternalServerError, httpx.Failure("Internal server error", path, "INTERNAL_SERVER_ERROR"))
}
