package notifications

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
}

func NewHandler(service Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service}
	handler.dispatcher = apigw.Dispatcher{
		Domain: "notifications",
		Logger: logger,
		Routes: handler.routes(),
	}
	return handler
}

func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) list(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.List(ctx, identity.Cognito.Subject)
}

func (handler *Handler) unreadCount(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.UnreadCount(ctx, identity.Cognito.Subject)
}
