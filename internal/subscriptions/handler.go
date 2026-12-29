package subscriptions

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
)

// Handler maps API Gateway subscription requests to the subscription service.
type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
	database   pg.QueryRower
}

// NewHandler creates the subscription API handler.
func NewHandler(service Service, database pg.QueryRower, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service, database: database}
	handler.dispatcher = apigw.Dispatcher{Domain: "subscriptions", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle dispatches one API Gateway request.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("subscriptions", func(ctx context.Context, subject, _ string) (string, error) {
		return authz.ResolveUserID(ctx, handler.database, subject, authz.ReadOperation("subscriptions"))
	})
	return map[string]apigw.Route{
		"GET /api/v1/subscriptions":               {Middleware: []apigw.Middleware{resolve}, MessageKey: "subscription.list.retrieved", Handle: handler.list, MapError: handler.mapError},
		"GET /api/v1/subscriptions/current":       {Middleware: []apigw.Middleware{resolve}, MessageKey: "subscription.current.retrieved", Handle: handler.current, MapError: handler.mapError},
		"POST /api/v1/subscriptions/checkout":     {Middleware: []apigw.Middleware{resolve}, MessageKey: "subscription.checkout.created", Handle: handler.checkout, MapError: handler.mapError},
		"POST /api/v1/subscriptions/portal":       {Middleware: []apigw.Middleware{resolve}, MessageKey: "subscription.portal.created", Handle: handler.portal, MapError: handler.mapError},
		"PATCH /api/v1/subscriptions/{id}/cancel": {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "subscription id must be a UUID")}, MessageKey: "subscription.canceled", Handle: handler.cancel, MapError: handler.mapError},
	}
}

func (handler *Handler) list(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.List(ctx, identity.UserID)
}
func (handler *Handler) current(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Current(ctx, identity.UserID)
}
func (handler *Handler) checkout(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body struct {
		PlanID string `json:"planId"`
	}
	raw := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.BadRequestError(err)
		}
		raw = decoded
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, httpx.BadRequestError(err)
	}
	if !apigw.ValidUUID(body.PlanID) {
		return nil, httpx.BadRequestError(errors.New("planId must be a UUID"))
	}
	return handler.service.Checkout(ctx, identity.UserID, body.PlanID)
}
func (handler *Handler) portal(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Portal(ctx, identity.UserID)
}
func (handler *Handler) cancel(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return nil, handler.service.Cancel(ctx, identity.UserID, identity.PathID)
}

func (handler *Handler) mapError(err error) error {
	switch {
	case errors.Is(err, ErrPlanNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Plan not found.", err)
	case errors.Is(err, ErrAlreadyPending):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "There is already an active or pending subscription for this plan.", err)
	case errors.Is(err, ErrNoCurrent):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "User has no active subscription.", err)
	case errors.Is(err, ErrSubscriptionNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Subscription not found.", err)
	case errors.Is(err, ErrNotOwned):
		return httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", "Not authorized to cancel this subscription.", err)
	case errors.Is(err, ErrFreePlan):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "The free plan cannot be canceled.", err)
	case errors.Is(err, ErrProviderUnsupported):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "This subscription provider is no longer supported.", err)
	case errors.Is(err, ErrProviderUnlinked):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Polar subscription is not linked.", err)
	case errors.Is(err, ErrCustomerUnlinked):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Polar customer is not linked", err)
	case errors.Is(err, ErrNoPolarSubscription):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "No Polar subscription found for this user.", err)
	}
	var validation *apigw.ValidationError
	if errors.As(err, &validation) {
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", validation.Error(), err)
	}
	return err
}
