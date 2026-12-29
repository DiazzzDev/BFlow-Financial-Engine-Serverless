package recurringcrud

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// Handler routes the recurring transaction API operations.
type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
}

// NewHandler creates the Lambda handler for recurring transaction CRUD.
func NewHandler(service Service, logger *slog.Logger) *Handler {
	handler := &Handler{service: service}
	if logger == nil {
		logger = slog.Default()
	}
	handler.dispatcher = apigw.Dispatcher{Domain: "recurring-crud", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle dispatches one API Gateway request to its recurring transaction route.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) routes() map[string]apigw.Route {
	resolve := handler.resolveUser()
	validateID := apigw.ValidatePathUUID("id", "recurring transaction id must be a UUID")
	validateWallet := apigw.ValidateWalletUUID("walletId", "wallet id must be a UUID")
	return map[string]apigw.Route{
		"GET /api/v1/recurring":                   {Middleware: []apigw.Middleware{resolve}, Handle: handler.listUser, MapError: handler.transportError},
		"GET /api/v1/recurring/{id}":              {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.get, MapError: handler.transportError},
		"GET /api/v1/recurring/wallet/{walletId}": {Middleware: []apigw.Middleware{resolve, validateWallet}, Handle: handler.listWallet, MapError: handler.transportError},
		"POST /api/v1/recurring":                  {Middleware: []apigw.Middleware{resolve}, Handle: handler.create, MapError: handler.transportError},
		"PUT /api/v1/recurring/{id}":              {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.update, MapError: handler.transportError},
		"DELETE /api/v1/recurring/{id}":           {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.delete, NoContent: true, NoContentStatusCode: http.StatusOK, MapError: handler.transportError},
		"PATCH /api/v1/recurring/{id}/activate":   {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.activate, NoContent: true, NoContentStatusCode: http.StatusOK, MapError: handler.transportError},
		"PATCH /api/v1/recurring/{id}/deactivate": {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.deactivate, NoContent: true, NoContentStatusCode: http.StatusOK, MapError: handler.transportError},
		"PATCH /api/v1/recurring/{id}/end-date":   {Middleware: []apigw.Middleware{resolve, validateID}, Handle: handler.updateEndDate, NoContent: true, NoContentStatusCode: http.StatusNoContent, MapError: handler.transportError},
	}
}

func (handler *Handler) resolveUser() apigw.Middleware {
	return func(ctx context.Context, request apigw.Request, identity apigw.Identity) (apigw.Identity, error) {
		userID, err := handler.service.ResolveUser(ctx, identity.Cognito.Subject)
		if err != nil {
			return apigw.Identity{}, mapError(err, i18n.Language(request.Headers))
		}
		identity.UserID = userID
		return identity, nil
	}
}

func (handler *Handler) listUser(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	items, err := handler.service.ListUser(ctx, identity.UserID)
	if err != nil {
		return nil, mapError(err, i18n.Language(request.Headers))
	}
	return raw(items, http.StatusOK)
}

func (handler *Handler) listWallet(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	items, err := handler.service.ListWallet(ctx, identity.WalletID, identity.UserID)
	if err != nil {
		return nil, mapError(err, i18n.Language(request.Headers))
	}
	return raw(items, http.StatusOK)
}

func (handler *Handler) get(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	item, err := handler.service.Get(ctx, identity.PathID, identity.UserID)
	if err != nil {
		return nil, mapError(err, i18n.Language(request.Headers))
	}
	return raw(item, http.StatusOK)
}

func (handler *Handler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	today, err := businessToday()
	if err != nil {
		return nil, err
	}
	value, err := decodeRequest(request, today)
	if err != nil {
		return nil, err
	}
	item, err := handler.service.Create(ctx, identity.UserID, value, today)
	if err != nil {
		return nil, mapError(err, i18n.Language(request.Headers))
	}
	return raw(item, http.StatusOK)
}

func (handler *Handler) update(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	today, err := businessToday()
	if err != nil {
		return nil, err
	}
	value, err := decodeRequest(request, today)
	if err != nil {
		return nil, err
	}
	item, err := handler.service.Update(ctx, identity.PathID, identity.UserID, value, today)
	if err != nil {
		return nil, mapError(err, i18n.Language(request.Headers))
	}
	return raw(item, http.StatusOK)
}

func (handler *Handler) activate(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return nil, mapError(handler.service.Toggle(ctx, identity.PathID, identity.UserID, true), i18n.Language(request.Headers))
}

func (handler *Handler) deactivate(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return nil, mapError(handler.service.Toggle(ctx, identity.PathID, identity.UserID, false), i18n.Language(request.Headers))
}

func (handler *Handler) updateEndDate(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	endDate, err := parseEndDate(request.Body, request.IsBase64Encoded)
	if err != nil {
		return nil, err
	}
	return nil, mapError(handler.service.SetEndDate(ctx, identity.PathID, identity.UserID, endDate), i18n.Language(request.Headers))
}

func (handler *Handler) delete(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return nil, mapError(handler.service.Delete(ctx, identity.PathID, identity.UserID), i18n.Language(request.Headers))
}

func (handler *Handler) transportError(err error) error {
	var validation *apigw.ValidationError
	if errors.As(err, &validation) {
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", validation.Error(), err)
	}
	return mapError(err, "es")
}

func businessToday() (time.Time, error) {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return time.Time{}, fmt.Errorf("load recurring business timezone: %w", err)
	}
	now := time.Now().In(location)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location), nil
}

func raw(value any, status int) (apigw.RawResponse, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return apigw.RawResponse{}, fmt.Errorf("encode recurring response: %w", err)
	}
	return apigw.RawResponse{StatusCode: status, Body: string(body)}, nil
}
