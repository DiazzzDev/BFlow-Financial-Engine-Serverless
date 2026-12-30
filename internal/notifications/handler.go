package notifications

import (
	"context"
	"log/slog"
	"net/http"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// Handler is the public type used by this package.
type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
}

// NewHandler constructs a new Handler.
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

// Handle handles a request using this package.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) list(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.List(ctx, identity.Cognito.Subject)
}

func (handler *Handler) unreadCount(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.UnreadCount(ctx, identity.Cognito.Subject)
}

func (handler *Handler) markRead(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	id := request.PathParameters["id"]
	if id == "" {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "", "notification id is required", nil)
	}
	return nil, handler.service.MarkRead(ctx, identity.Cognito.Subject, id)
}
func (handler *Handler) registerDevice(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var input struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := json.Unmarshal([]byte(request.Body), &input); err != nil {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "", "invalid device request", err)
	}
	if input.Token == "" || (input.Platform != "WEB" && input.Platform != "ANDROID" && input.Platform != "IOS") {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "", "token and valid platform are required", nil)
	}
	return nil, handler.service.RegisterDevice(ctx, identity.Cognito.Subject, input.Token, input.Platform)
}
func (handler *Handler) unregisterDevice(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	token := request.Query.Get("token")
	if token == "" {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "", "token is required", nil)
	}
	return nil, handler.service.UnregisterDevice(ctx, identity.Cognito.Subject, token)
}
