package categories

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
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
	_, err := apigw.Chain(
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
	return route(handler, ctx, request)
}

func (handler *Handler) list(ctx context.Context, request apigw.Request) (events.APIGatewayV2HTTPResponse, error) {
	categories, err := handler.service.ListCategories(ctx)
	if err != nil {
		return handler.internalError(request.Path, err)
	}
	message, err := i18n.Message("category.retrieved", i18n.Language(request.Headers))
	if err != nil {
		return handler.internalError(request.Path, err)
	}
	return httpx.JSON(http.StatusOK, httpx.Success(message, categories, request.Path))
}

func (handler *Handler) internalError(path string, err error) (events.APIGatewayV2HTTPResponse, error) {
	var repositoryErr *repositoryError
	operation := "list categories"
	if errors.As(err, &repositoryErr) {
		operation = repositoryErr.operation
	}
	handler.logger.Error("read API request failed", "domain", "categories", "operation", operation, "path", path, "error", err)
	return httpx.JSON(http.StatusInternalServerError, httpx.Failure("Internal server error", path, "INTERNAL_SERVER_ERROR"))
}
