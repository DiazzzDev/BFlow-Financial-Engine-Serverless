package budgets

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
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
		Domain: "budgets", Logger: logger, Routes: handler.routes(),
	}
	return handler
}

// Handle handles a request using this package.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) list(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	values, err := request.QueryValues()
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	page, err := paging.ParseRequest(values)
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	filter, err := parseFilter(values)
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	result, err := handler.service.List(ctx, identity.UserID, filter, page)
	if err != nil {
		return nil, err
	}
	return paging.NewResponse(result.Items, result.Total, len(result.Items), page), nil
}

func (handler *Handler) walletBudgets(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.WalletBudgets(ctx, identity.UserID, identity.WalletID)
}

func (handler *Handler) status(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.BudgetStatus(ctx, identity.UserID, identity.PathID)
}

func (handler *Handler) detail(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.BudgetDetail(ctx, identity.UserID, identity.PathID)
}

func (handler *Handler) summary(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.BudgetSummary(ctx, identity.UserID, identity.WalletID)
}
