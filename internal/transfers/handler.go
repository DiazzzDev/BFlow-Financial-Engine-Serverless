package transfers

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

const routePath = "/api/v1/tranfers"

type WriteHandler struct {
	service  Service
	dispatch apigw.Dispatcher
}

func NewWriteHandler(service Service, logger *slog.Logger) *WriteHandler {
	handler := &WriteHandler{service: service}
	resolve := apigw.ResolveUser("transfers.write", func(ctx context.Context, subject, _ string) (string, error) {
		return service.ResolveUser(ctx, subject)
	})
	handler.dispatch = apigw.Dispatcher{Domain: "transfers-write", Logger: logger, Routes: map[string]apigw.Route{
		"POST " + routePath: {Middleware: []apigw.Middleware{resolve}, Handle: handler.create},
	}}
	return handler
}

func (handler *WriteHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatch.Handle(ctx, event)
}

func (handler *WriteHandler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decode(request.Body, request.IsBase64Encoded, request.Headers)
	if err != nil {
		return nil, err
	}
	item, err := handler.service.Create(ctx, identity.UserID, input)
	if err != nil {
		return nil, err
	}
	message, err := i18n.Message("transfer.completed", input.Language)
	if err != nil {
		return nil, err
	}
	body, err := httpx.Marshal(httpx.Success(message, item, request.Path))
	if err != nil {
		return nil, err
	}
	return apigw.RawResponse{StatusCode: http.StatusCreated, Body: string(body),
		Headers: map[string]string{"location": transferLocation(request, item.ID)}}, nil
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
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}
