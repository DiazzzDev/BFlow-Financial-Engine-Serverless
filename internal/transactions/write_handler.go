package transactions

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// WriteHandler is the public type used by this package.
type WriteHandler struct {
	service   WriteService
	csvImport *CSVImportService
	idem      idempotency.Middleware
	kind      string
	dispatch  apigw.Dispatcher
	notifier  effects.Notifier
}

// NewWriteHandler constructs a new WriteHandler.
func NewWriteHandler(service WriteService, middleware idempotency.Middleware, kind string, logger *slog.Logger) *WriteHandler {
	return NewWriteHandlerWithNotifier(service, middleware, kind, logger, nil)
}

// NewWriteHandlerWithNotifier constructs a new WriteHandlerWithNotifier.
func NewWriteHandlerWithNotifier(service WriteService, middleware idempotency.Middleware, kind string, logger *slog.Logger, notifier effects.Notifier) *WriteHandler {
	return NewWriteHandlerWithCSVImport(WriteHandlerConfig{Service: service, Middleware: middleware, Kind: kind, Logger: logger, Notifier: notifier})
}

// WriteHandlerConfig contains the services and adapters used by a transaction write handler.
type WriteHandlerConfig struct {
	Service    WriteService
	Middleware idempotency.Middleware
	Kind       string
	Logger     *slog.Logger
	Notifier   effects.Notifier
	CSVImport  *CSVImportService
}

// NewWriteHandlerWithCSVImport wires write routes and an optional CSV import route.
func NewWriteHandlerWithCSVImport(config WriteHandlerConfig) *WriteHandler {
	if config.Kind != "income" && config.Kind != "expense" {
		panic("transaction write kind must be income or expense")
	}
	handler := &WriteHandler{service: config.Service, csvImport: config.CSVImport, idem: config.Middleware, kind: config.Kind, notifier: config.Notifier}
	handler.dispatch = apigw.Dispatcher{Domain: config.Kind + "-write", Logger: config.Logger, Routes: handler.routes()}
	return handler
}

// Handle handles a request using this package.
func (handler *WriteHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	ctx = effects.WithBeforeCommitNotifier(ctx, handler.notifier)
	ctx, _ = effects.WithBatch(ctx)
	return handler.dispatch.Handle(ctx, event)
}

func (handler *WriteHandler) routes() map[string]apigw.Route {
	base := "/api/v1/" + handler.kind + "s"
	name := strings.ToUpper(handler.kind) + "S"
	resolve := apigw.ResolveUser(handler.kind+".write", func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject)
	})
	routes := map[string]apigw.Route{
		"POST " + base: {Middleware: []apigw.Middleware{resolve}, MessageKey: handler.kind + ".created", StatusCode: http.StatusCreated,
			Handle: handler.create, MapError: handler.mapError, After: handler.audit(name)},
		"POST " + base + "/quick": {Middleware: []apigw.Middleware{resolve},
			Handle: handler.createQuick, MapError: handler.mapError, After: handler.audit(name)},
		"PUT " + base + "/{id}": {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "transaction id must be a UUID")}, MessageKey: handler.kind + ".updated", ResponsePath: base,
			Handle: handler.update, MapError: handler.mapError, After: handler.audit(name)},
		"DELETE " + base + "/{id}": {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "transaction id must be a UUID")}, NoContent: true,
			Handle: handler.delete, MapError: handler.mapError, After: handler.audit(name)},
	}
	if handler.kind == "expense" && handler.csvImport != nil {
		routes["POST /api/v1/import/csv"] = apigw.Route{Middleware: []apigw.Middleware{resolve}, MessageKey: "transactionImport.processed",
			Handle: handler.importCSV, MapError: handler.mapError, After: func(ctx context.Context, _ apigw.Request, _ apigw.Identity, status int) error {
				handler.dispatchNotifications(ctx, status)
				return nil
			}}
	}
	return routes
}

func (handler *WriteHandler) audit(resource string) apigw.AfterResponse {
	return func(ctx context.Context, request apigw.Request, identity apigw.Identity, status int) error {
		handler.dispatchNotifications(ctx, status)
		if identity.UserID == "" {
			return nil
		}
		return handler.service.RecordAudit(ctx, identity.UserID, request.Method, request.Path, resource, status)
	}
}

func (handler *WriteHandler) dispatchNotifications(ctx context.Context, status int) {
	if handler.notifier == nil || status >= http.StatusBadRequest {
		return
	}
	batch := effects.FromContext(ctx)
	if batch == nil {
		return
	}
	for _, notification := range batch.Drain() {
		if err := handler.notifier.Dispatch(ctx, notification); err != nil {
			slog.ErrorContext(ctx, "post-commit notification delivery failed", "notification_id", notification.ID, "error", err)
		}
	}
}

func (handler *WriteHandler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	key := header(request.Headers, "Idempotency-Key")
	if strings.TrimSpace(key) == "" {
		return handler.idempotencyFailure(request, idempotency.ErrKeyRequired)
	}
	input, err := decodeWriteBody(request.Body, request.IsBase64Encoded, request.Headers)
	if err != nil {
		return nil, err
	}
	result, err := handler.idem.Execute(ctx, idempotency.Request{Key: key, UserID: identity.UserID, Endpoint: request.Path, Body: rawRequestBody(request)}, func(ctx context.Context, tx idempotency.Transaction) (idempotency.Result, error) {
		item, err := handler.service.Create(ctx, tx, identity.UserID, input, handler.kind)
		if err != nil {
			return idempotency.Result{}, err
		}
		message, err := i18n.Message(handler.kind+".created", i18n.Language(request.Headers))
		if err != nil {
			return idempotency.Result{}, err
		}
		response, err := httpx.JSON(http.StatusCreated, httpx.Success(message, item, request.Path))
		if err != nil {
			return idempotency.Result{}, err
		}
		return idempotency.Result{StatusCode: response.StatusCode, Body: []byte(response.Body)}, nil
	})
	if err != nil {
		if errors.Is(err, idempotency.ErrConflict) || errors.Is(err, idempotency.ErrKeyRequired) {
			return handler.idempotencyFailure(request, err)
		}
		return nil, handler.mapError(err)
	}
	return apigw.RawResponse{StatusCode: result.StatusCode, Body: string(result.Body), SkipAfter: result.Replayed}, nil
}

func (handler *WriteHandler) createQuick(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	key := header(request.Headers, "Idempotency-Key")
	if strings.TrimSpace(key) == "" {
		return handler.idempotencyFailure(request, idempotency.ErrKeyRequired)
	}
	input, err := decodeQuickWriteBody(request.Body, request.IsBase64Encoded, request.Headers)
	if err != nil {
		return nil, err
	}
	result, err := handler.idem.Execute(ctx, idempotency.Request{Key: key, UserID: identity.UserID, Endpoint: request.Path, Body: rawRequestBody(request)}, func(ctx context.Context, tx idempotency.Transaction) (idempotency.Result, error) {
		item, err := handler.service.CreateQuick(ctx, tx, identity.UserID, input, handler.kind)
		if err != nil {
			return idempotency.Result{}, err
		}
		body, err := json.Marshal(item)
		if err != nil {
			return idempotency.Result{}, err
		}
		return idempotency.Result{StatusCode: http.StatusOK, Body: body}, nil
	})
	if err != nil {
		if errors.Is(err, idempotency.ErrConflict) || errors.Is(err, idempotency.ErrKeyRequired) {
			return handler.idempotencyFailure(request, err)
		}
		return nil, handler.mapError(err)
	}
	return apigw.RawResponse{StatusCode: result.StatusCode, Body: string(result.Body), SkipAfter: result.Replayed}, nil
}

func (handler *WriteHandler) idempotencyFailure(request apigw.Request, err error) (any, error) {
	response, responseErr := httpx.ErrorResponse(handler.mapError(err), request.Path)
	if responseErr != nil {
		return nil, responseErr
	}
	return apigw.RawResponse{StatusCode: response.StatusCode, Body: response.Body, SkipAfter: true}, nil
}

func (handler *WriteHandler) update(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decodeWriteBody(request.Body, request.IsBase64Encoded, request.Headers)
	if err != nil {
		return nil, err
	}
	return handler.service.Update(ctx, identity.UserID, identity.PathID, input, handler.kind)
}

func (handler *WriteHandler) delete(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return nil, handler.service.Delete(ctx, identity.UserID, identity.PathID, handler.kind)
}

func (handler *WriteHandler) importCSV(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	walletID, content, err := decodeCSVUpload(request)
	if err != nil {
		return nil, err
	}
	return handler.csvImport.Import(ctx, identity.UserID, walletID, i18n.Language(request.Headers), content)
}

func (handler *WriteHandler) mapError(err error) error {
	switch {
	case errors.Is(err, httpx.ErrUserNotFound), errors.Is(err, httpx.ErrAccountNotActive), errors.Is(err, httpx.ErrWalletAccessDenied), errors.Is(err, httpx.ErrWalletDenied):
		return err
	case errors.Is(err, idempotency.ErrKeyRequired):
		return httpx.NewAPIError(http.StatusBadRequest, "", "Idempotency-Key header is required", err)
	case errors.Is(err, idempotency.ErrConflict):
		return httpx.NewAPIError(http.StatusConflict, "", "Idempotency-Key already used with a different request body", err)
	default:
		var categoryErr categoryTypeError
		if errors.As(err, &categoryErr) {
			key := "category.invalidType.income"
			if categoryErr.kind == "expense" {
				key = "category.invalidType.expense"
			}
			message, messageErr := i18n.Message(key, categoryErr.language)
			if messageErr == nil {
				message = strings.ReplaceAll(message, "%s", categoryErr.actual)
			}
			return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, err)
		}
		var validation *apigw.ValidationError
		if errors.As(err, &validation) {
			return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", validation.Error(), err)
		}
		var apiError *httpx.APIError
		if errors.As(err, &apiError) {
			return err
		}
		return httpx.InternalError("write "+handler.kind, err)
	}
}

func header(headers map[string]string, name string) string {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

func rawRequestBody(request apigw.Request) []byte {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		if decoded, err := base64.StdEncoding.DecodeString(request.Body); err == nil {
			return decoded
		}
	}
	return body
}
