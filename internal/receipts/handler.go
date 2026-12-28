package receipts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type Handler struct {
	service  *Service
	dispatch apigw.Dispatcher
	notifier effects.Notifier
}

func NewHandler(service *Service, logger *slog.Logger, notifier effects.Notifier) *Handler {
	handler := &Handler{service: service, notifier: notifier}
	handler.dispatch = apigw.Dispatcher{Domain: "receipts", Logger: logger, Routes: handler.routes()}
	return handler
}

func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	ctx = effects.WithBeforeCommitNotifier(ctx, handler.notifier)
	ctx, _ = effects.WithBatch(ctx)
	return handler.dispatch.Handle(ctx, event)
}

func (handler *Handler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("receipts.write", func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject)
	})
	v1 := map[string]apigw.Route{
		"POST /api/v1/receipts":              {Middleware: []apigw.Middleware{resolve}, MessageKey: "receipt.registered", StatusCode: http.StatusCreated, Handle: handler.register, MapError: handler.mapError, After: handler.audit},
		"GET /api/v1/receipts/{id}":          {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "receipt id must be a UUID")}, MessageKey: "receipt.status.retrieved", Handle: handler.get, MapError: handler.mapError, After: handler.audit},
		"POST /api/v1/receipts/{id}/confirm": {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "receipt id must be a UUID")}, MessageKey: "receipt.confirmed", Handle: handler.confirm, MapError: handler.mapError, After: handler.audit},
		"DELETE /api/v1/receipts/{id}":       {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "receipt id must be a UUID")}, MessageKey: "receipt.discarded", Handle: handler.discard, MapError: handler.mapError, After: handler.audit},
	}
	v2 := make(map[string]apigw.Route, len(v1))
	for route, definition := range v1 {
		v2[strings.Replace(route, "/api/v1/", "/api/v2/", 1)] = definition
	}
	for route, definition := range v2 {
		v1[route] = definition
	}
	return v1
}

func (handler *Handler) register(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var input RegisterInput
	if err := decodeReceiptJSON(request, &input); err != nil {
		return nil, err
	}
	return handler.service.Register(ctx, identity.UserID, input)
}

func (handler *Handler) get(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Get(ctx, identity.UserID, identity.PathID)
}

func (handler *Handler) confirm(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var input ConfirmInput
	if err := decodeReceiptJSON(request, &input); err != nil {
		return nil, err
	}
	return handler.service.Confirm(ctx, identity.UserID, identity.PathID, input)
}

func (handler *Handler) discard(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	if err := handler.service.Discard(ctx, identity.UserID, identity.PathID); err != nil {
		return nil, err
	}
	return nil, nil
}

func (handler *Handler) audit(ctx context.Context, request apigw.Request, identity apigw.Identity, status int) error {
	if status < http.StatusBadRequest {
		handler.dispatchNotifications(ctx)
	}
	return handler.service.RecordAudit(ctx, identity.UserID, request.Method, request.Path, status)
}

func (handler *Handler) dispatchNotifications(ctx context.Context) {
	if handler.notifier == nil {
		return
	}
	batch := effects.FromContext(ctx)
	if batch == nil {
		return
	}
	for _, notification := range batch.Drain() {
		if err := handler.notifier.Dispatch(ctx, notification); err != nil {
			slog.ErrorContext(ctx, "receipt transaction notification delivery failed", "notification_id", notification.ID, "error", err)
		}
	}
}

func (handler *Handler) mapError(err error) error {
	if errors.Is(err, ErrReceiptNotFound) {
		return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Receipt not found.", err)
	}
	return err
}

func decodeReceiptJSON(request apigw.Request, target any) error {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return httpx.NewAPIError(400, "BAD_REQUEST", "Request body is not valid base64.", err)
		}
		body = decoded
	}
	contentType := ""
	for key, value := range request.Headers {
		if strings.EqualFold(key, "content-type") {
			contentType = strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
		}
	}
	if contentType != "application/json" {
		return httpx.NewAPIError(415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json.", nil)
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Request body is not valid JSON.", err)
	}
	return nil
}
