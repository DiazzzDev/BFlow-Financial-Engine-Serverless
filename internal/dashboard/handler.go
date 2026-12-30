package dashboard

import (
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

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
		Domain: "dashboard", Logger: logger, Routes: handler.routes(),
	}
	return handler
}

// Handle handles a request using this package.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) balance(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	var walletID *string
	if identity.WalletID != "" {
		walletID = &identity.WalletID
	}
	return handler.service.Balance(ctx, identity.UserID, walletID)
}

func (handler *Handler) averages(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Averages(ctx, identity.UserID)
}

func (handler *Handler) recent(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	values, err := request.QueryValues()
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	filter, err := parseRecentFilter(values)
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	return handler.service.RecentActivity(ctx, identity.UserID, filter)
}

func (handler *Handler) budgetsHealth(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.BudgetsHealth(ctx, identity.UserID)
}

func parseRecentFilter(values url.Values) (RecentFilter, error) {
	activityType := values.Get("type")
	if activityType == "" {
		activityType = "ALL"
	}
	if activityType != "ALL" && activityType != "INCOME" && activityType != "EXPENSE" {
		return RecentFilter{}, &apigw.ValidationError{Message: "unsupported activity type"}
	}
	limit := 5
	if raw := values.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return RecentFilter{}, &apigw.ValidationError{Message: "limit must be an integer"}
		}
		limit = parsed
	}
	if limit < 1 {
		limit = 1
	} else if limit > 50 {
		limit = 50
	}
	query := strings.TrimSpace(values.Get("query"))
	runes := []rune(query)
	if len(runes) > 100 {
		query = string(runes[:100])
	}
	return RecentFilter{Type: activityType, Pattern: "%" + strings.ToLower(query) + "%", Limit: limit}, nil
}
