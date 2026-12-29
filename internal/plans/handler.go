package plans

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// Handler maps API Gateway plan requests to the plan service.
type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
}

// NewHandler wires the plan routes to their service and logger.
func NewHandler(service Service, logger *slog.Logger) *Handler {
	handler := &Handler{service: service}
	handler.dispatcher = apigw.Dispatcher{Domain: "plans", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle dispatches one API Gateway request to a plan route.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) list(ctx context.Context, _ apigw.Request, _ apigw.Identity) (any, error) {
	return handler.service.List(ctx)
}

func (handler *Handler) get(ctx context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	return handler.service.Get(ctx, request.PathParameters["id"])
}

func (handler *Handler) mapError(err error) error {
	var validation *apigw.ValidationError
	if errors.As(err, &validation) {
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", validation.Error(), err)
	}
	if errors.Is(err, ErrNotFound) {
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Plan not found.", err)
	}
	return err
}
