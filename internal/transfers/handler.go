package transfers

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

const routePath = "/api/v1/tranfers"

// WriteHandler is the public type used by this package.
type WriteHandler struct {
	service  Service
	idem     idempotency.Middleware
	dispatch apigw.Dispatcher
}

// NewWriteHandler constructs a new WriteHandler.
func NewWriteHandler(service Service, idem idempotency.Middleware, logger *slog.Logger) *WriteHandler {
	handler := &WriteHandler{service: service, idem: idem}
	resolve := apigw.ResolveUser("transfers.write", func(ctx context.Context, subject, _ string) (string, error) {
		return service.ResolveUser(ctx, subject)
	})
	handler.dispatch = apigw.Dispatcher{Domain: "transfers-write", Logger: logger, Routes: map[string]apigw.Route{
		"POST " + routePath: {Middleware: []apigw.Middleware{resolve}, Handle: handler.create},
	}}
	return handler
}

// Handle handles a request using this package.
func (handler *WriteHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatch.Handle(ctx, event)
}

func (handler *WriteHandler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decode(request.Body, request.IsBase64Encoded, request.Headers)
	if err != nil {
		return nil, err
	}
	key, present := requestHeaderValue(request.Headers, "Idempotency-Key")
	if present {
		return handler.createIdempotent(ctx, request, identity.UserID, input, key)
	}
	return handler.createWithoutKey(ctx, request, identity.UserID, input)
}

func (handler *WriteHandler) createWithoutKey(ctx context.Context, request apigw.Request, userID string, input TransferInput) (any, error) {
	item, err := handler.service.Create(ctx, userID, input)
	if err != nil {
		return nil, err
	}
	body, err := transferSuccessBody(request, input, item)
	if err != nil {
		return nil, err
	}
	return apigw.RawResponse{StatusCode: http.StatusCreated, Body: string(body),
		Headers: map[string]string{"location": transferLocation(request, item.ID)}}, nil
}

func (handler *WriteHandler) createIdempotent(ctx context.Context, request apigw.Request, userID string, input TransferInput, key string) (any, error) {
	var location string
	result, err := handler.idem.Execute(ctx, idempotency.Request{Key: key, UserID: userID, Endpoint: request.Path, Body: transferRequestBody(request)}, func(ctx context.Context, tx idempotency.Transaction) (idempotency.Result, error) {
		item, createErr := handler.service.CreateInTransaction(ctx, tx, userID, input)
		if createErr != nil {
			return idempotency.Result{}, createErr
		}
		body, bodyErr := transferSuccessBody(request, input, item)
		if bodyErr != nil {
			return idempotency.Result{}, bodyErr
		}
		location = transferLocation(request, item.ID)
		return idempotency.Result{StatusCode: http.StatusCreated, Body: body}, nil
	})
	if err != nil {
		return nil, transferIdempotencyError(err)
	}
	response := apigw.RawResponse{StatusCode: result.StatusCode, Body: string(result.Body), SkipAfter: result.Replayed}
	if location != "" {
		response.Headers = map[string]string{"location": location}
	}
	return response, nil
}

func transferSuccessBody(request apigw.Request, input TransferInput, item TransferResponse) ([]byte, error) {
	message, err := i18n.Message("transfer.completed", input.Language)
	if err != nil {
		return nil, err
	}
	return httpx.Marshal(httpx.Success(message, item, request.Path))
}

func transferIdempotencyError(err error) error {
	switch {
	case errors.Is(err, idempotency.ErrKeyRequired):
		return httpx.NewAPIError(http.StatusBadRequest, "", idempotency.ErrKeyRequired.Error(), err)
	case errors.Is(err, idempotency.ErrConflict):
		return httpx.NewAPIError(http.StatusConflict, "", idempotency.ErrConflict.Error(), err)
	default:
		return err
	}
}

func transferRequestBody(request apigw.Request) []byte {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		if decoded, err := base64.StdEncoding.DecodeString(request.Body); err == nil {
			return decoded
		}
	}
	return body
}

func transferLocation(request apigw.Request, id string) string {
	path := request.Path + "/" + id
	if request.DomainName == "" {
		return path
	}
	scheme := requestHeader(request.Headers, "x-forwarded-proto")
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + request.DomainName + path
}

func requestHeader(headers map[string]string, name string) string {
	value, _ := requestHeaderValue(headers, name)
	return value
}

func requestHeaderValue(headers map[string]string, name string) (string, bool) {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}
