package receipts

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// Handler is the public type used by this package.
type Handler struct {
	service  *Service
	dispatch apigw.Dispatcher
	notifier effects.Notifier
}

// NewHandler constructs a new Handler.
func NewHandler(service *Service, logger *slog.Logger, notifier effects.Notifier) *Handler {
	handler := &Handler{service: service, notifier: notifier}
	handler.dispatch = apigw.Dispatcher{Domain: "receipts", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle handles a request using this package.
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
		"POST /api/v1/receipts/upload":       {Middleware: []apigw.Middleware{resolve}, MessageKey: "receipt.registered", StatusCode: http.StatusCreated, Handle: handler.uploadDirect, MapError: handler.mapError, After: handler.audit},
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

func (handler *Handler) uploadDirect(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decodeReceiptMultipart(request)
	if err != nil {
		return nil, err
	}
	return handler.service.UploadDirect(ctx, identity.UserID, input)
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
	if err := decoder.Decode(target); err != nil {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Request body is not valid JSON.", err)
	}
	return nil
}

const maxReceiptRequestBytes = 11 << 20

func decodeReceiptMultipart(request apigw.Request) (DirectUploadInput, error) {
	body, err := receiptRequestBody(request)
	if err != nil {
		return DirectUploadInput{}, err
	}
	form, err := receiptMultipartForm(request, body)
	if err != nil {
		return DirectUploadInput{}, err
	}
	defer func() { _ = form.RemoveAll() }()
	part, err := receiptFilePart(form)
	if err != nil {
		return DirectUploadInput{}, err
	}
	content, err := readReceiptFile(part)
	if err != nil {
		return DirectUploadInput{}, err
	}
	walletID := ""
	if values := form.Value["walletId"]; len(values) > 0 {
		walletID = values[0]
	}
	return DirectUploadInput{Filename: part.Filename, ContentType: part.Header.Get("Content-Type"), Content: content, WalletID: walletID}, nil
}

func receiptRequestBody(request apigw.Request) ([]byte, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Request body is not valid base64.", err)
		}
		body = decoded
	}
	if len(body) > maxReceiptRequestBytes {
		return nil, httpx.NewAPIError(400, "INVALID_FILE", "Receipt upload exceeds the maximum request size.", nil)
	}
	return body, nil
}

func receiptMultipartForm(request apigw.Request, body []byte) (*multipart.Form, error) {
	contentType := ""
	for key, value := range request.Headers {
		if strings.EqualFold(key, "content-type") {
			contentType = value
		}
	}
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
		return nil, httpx.NewAPIError(415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be multipart/form-data.", err)
	}
	form, err := multipart.NewReader(bytes.NewReader(body), parameters["boundary"]).ReadForm(1 << 20)
	if err != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Multipart receipt upload is malformed.", err)
	}
	return form, nil
}

func receiptFilePart(form *multipart.Form) (*multipart.FileHeader, error) {
	parts := form.File["file"]
	if len(parts) == 0 {
		return nil, httpx.NewAPIError(400, "INVALID_FILE", "Receipt file is required.", nil)
	}
	part := parts[0]
	if part.Size > 10<<20 {
		return nil, httpx.NewAPIError(400, "INVALID_FILE", "Receipt file exceeds the maximum size of 10 MiB.", nil)
	}
	return part, nil
}

func readReceiptFile(part *multipart.FileHeader) ([]byte, error) {
	file, err := part.Open()
	if err != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Receipt file could not be read.", err)
	}
	content, readErr := io.ReadAll(io.LimitReader(file, (10<<20)+1))
	closeErr := file.Close()
	if readErr != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Receipt file could not be read.", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close multipart receipt file: %w", closeErr)
	}
	if len(content) > 10<<20 {
		return nil, httpx.NewAPIError(400, "INVALID_FILE", "Receipt file exceeds the maximum size of 10 MiB.", nil)
	}
	return content, nil
}
