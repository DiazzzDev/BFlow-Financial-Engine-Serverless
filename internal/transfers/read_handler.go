package transfers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

// ReadHandler dispatches transfer history requests.
type ReadHandler struct{ dispatcher apigw.Dispatcher }

// NewReadHandler wires the transfer history routes to their service.
func NewReadHandler(service ReadService, logger *slog.Logger) *ReadHandler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &ReadHandler{}
	resolve := apigw.ResolveUser("transfers.history", func(ctx context.Context, subject, _ string) (string, error) {
		return service.ResolveUser(ctx, subject)
	})
	handler.dispatcher = apigw.Dispatcher{Domain: "transfers", Logger: logger, Routes: map[string]apigw.Route{
		"GET /api/v1/tranfers":      {Middleware: []apigw.Middleware{resolve}, MessageKey: "transfers.retrieved", Handle: handler.list(service)},
		"GET /api/v1/tranfers/{id}": {Middleware: []apigw.Middleware{resolve, apigw.ValidatePathUUID("id", "transfer id must be a UUID")}, MessageKey: "transfer.retrieved", Handle: handler.get(service), MapError: transferReadError},
		"GET /api/v1/tranfers/wallet/{walletId}": {Middleware: []apigw.Middleware{resolve,
			apigw.ValidateWalletUUID("walletId", "wallet id must be a UUID")}, MessageKey: "transfers.retrieved", Handle: handler.list(service), MapError: transferReadError},
	}}
	return handler
}

func transferReadError(err error) error {
	var validation *apigw.ValidationError
	if errors.As(err, &validation) {
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", validation.Error(), err)
	}
	return err
}

func (handler *ReadHandler) get(service ReadService) func(context.Context, apigw.Request, apigw.Identity) (any, error) {
	return func(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
		item, err := service.Get(ctx, identity.UserID, request.PathParameters["id"])
		if !errors.Is(err, ErrTransferNotFound) {
			return item, err
		}
		message, messageErr := i18n.Message("transfer.notFound", i18n.Language(request.Headers))
		if messageErr != nil {
			return nil, messageErr
		}
		return nil, httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, err)
	}
}

// Handle dispatches one API Gateway request to a transfer history route.
func (handler *ReadHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *ReadHandler) list(service ReadService) func(context.Context, apigw.Request, apigw.Identity) (any, error) {
	return func(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
		values, err := request.QueryValues()
		if err != nil {
			return nil, httpx.BadRequestError(err)
		}
		pageRequest, err := paging.ParseRequest(values)
		if err != nil {
			return nil, httpx.BadRequestError(err)
		}
		result, err := service.List(ctx, identity.UserID, request.PathParameters["walletId"], pageRequest)
		if err != nil {
			return nil, err
		}
		return paging.NewResponse(result.Items, result.Total, len(result.Items), pageRequest), nil
	}
}
