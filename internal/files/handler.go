package files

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
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Handler maps file routes to the file service.
type Handler struct {
	service *Service
	logger  *slog.Logger
	api     apigw.Dispatcher
	idem    *idempotency.Middleware
}

// NewHandler builds the files API handler and its v1/v2 routes.
func NewHandler(service *Service, logger *slog.Logger, middleware ...idempotency.Middleware) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service, logger: logger}
	if len(middleware) > 0 {
		handler.idem = &middleware[0]
	}
	handler.api = apigw.Dispatcher{Domain: "files", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle dispatches a file request.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.api.Handle(ctx, event)
}

func (handler *Handler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("files.write", func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject)
	})
	v1 := map[string]apigw.Route{
		"POST /api/v1/files/presigned-upload": {Middleware: []apigw.Middleware{resolve}, MessageKey: "file.presignedUpload.generated", StatusCode: http.StatusCreated, Handle: handler.presign},
		"POST /api/v1/files/{id}/complete":    {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "file id must be a UUID")}, MessageKey: "file.upload.completed", Handle: handler.complete},
		"GET /api/v1/files/{id}/download":     {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "file id must be a UUID")}, MessageKey: "file.presignedDownload.generated", Handle: handler.download},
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

func (handler *Handler) presign(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	if handler.idem == nil {
		var input UploadInput
		if err := decodeJSON(request, &input); err != nil {
			return nil, err
		}
		return handler.service.Presign(ctx, identity.UserID, input)
	}
	message, err := i18n.Message("file.presignedUpload.generated", i18n.Language(request.Headers))
	if err != nil {
		return nil, httpx.InternalError("resolve file upload message", err)
	}
	result, err := handler.idem.Execute(ctx, idempotency.Request{Key: idempotencyHeader(request.Headers), UserID: identity.UserID, Endpoint: request.Path, Body: []byte(request.Body)}, func(ctx context.Context, tx idempotency.Transaction) (idempotency.Result, error) {
		var input UploadInput
		if err := decodeJSON(request, &input); err != nil {
			return idempotency.Result{}, err
		}
		response, err := handler.service.PresignInTransaction(ctx, tx, identity.UserID, input)
		if err != nil {
			return idempotency.Result{}, err
		}
		body, err := httpx.Marshal(httpx.Success(message, response, request.Path))
		if err != nil {
			return idempotency.Result{}, httpx.InternalError("marshal presigned file upload response", err)
		}
		return idempotency.Result{StatusCode: http.StatusCreated, Body: body}, nil
	})
	if errors.Is(err, idempotency.ErrKeyRequired) {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "", idempotency.ErrKeyRequired.Error(), err)
	}
	if errors.Is(err, idempotency.ErrConflict) {
		return nil, httpx.NewAPIError(http.StatusConflict, "", "Idempotency-Key already used with a different request body", err)
	}
	if err != nil {
		return nil, httpx.InternalError("execute idempotent file upload request", err)
	}
	return apigw.RawResponse{StatusCode: result.StatusCode, Body: string(result.Body)}, nil
}

func idempotencyHeader(headers map[string]string) string {
	for name, value := range headers {
		if strings.EqualFold(name, "Idempotency-Key") {
			return value
		}
	}
	return ""
}

func (handler *Handler) complete(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Complete(ctx, identity.UserID, identity.PathID, i18n.Language(request.Headers))
}

func (handler *Handler) download(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Download(ctx, identity.UserID, identity.PathID, i18n.Language(request.Headers))
}

func decodeJSON(request apigw.Request, target any) error {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return httpx.NewAPIError(400, "INVALID_REQUEST", "Request body is not valid base64.", err)
		}
		body = decoded
	}
	contentType := ""
	for name, value := range request.Headers {
		if strings.EqualFold(name, "content-type") {
			contentType = strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
		}
	}
	if contentType != "application/json" {
		return httpx.NewAPIError(415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json.", nil)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return httpx.NewAPIError(400, "INVALID_REQUEST", "Request body is not valid JSON.", err)
	}
	return nil
}
