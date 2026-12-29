package gmail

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
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
)

// Handler exposes Gmail integration routes through API Gateway.
type Handler struct {
	service    *Service
	database   pg.QueryRower
	dispatcher apigw.Dispatcher
}

// NewHandler creates the six Gmail integration API operations.
func NewHandler(service *Service, database pg.QueryRower, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service, database: database}
	handler.dispatcher = apigw.Dispatcher{Domain: "gmail", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle dispatches one API Gateway request to a Gmail route.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("gmail", func(ctx context.Context, subject, _ string) (string, error) {
		return authz.ResolveUserID(ctx, handler.database, subject, authz.ReadOperation("gmail"))
	})
	return map[string]apigw.Route{
		"GET /api/v1/integrations/gmail/status":   {Middleware: []apigw.Middleware{resolve}, MessageKey: "gmail.status.retrieved", Handle: handler.status, MapError: handler.mapError},
		"GET /api/v1/integrations/gmail/connect":  {Middleware: []apigw.Middleware{resolve}, MessageKey: "gmail.connect.started", Handle: handler.connect, MapError: handler.mapError},
		"GET /api/v1/integrations/gmail/callback": {Public: true, Handle: handler.callback, MapError: handler.mapError},
		"GET /api/v1/integrations/gmail/imports":  {Middleware: []apigw.Middleware{resolve}, MessageKey: "gmail.imports.retrieved", Handle: handler.imports, MapError: handler.mapError},
		"POST /api/v1/integrations/gmail/sync":    {Middleware: []apigw.Middleware{resolve}, MessageKey: "gmail.sync.queued", StatusCode: http.StatusAccepted, Handle: handler.sync, MapError: handler.mapError},
		"DELETE /api/v1/integrations/gmail":       {Middleware: []apigw.Middleware{resolve}, NoContent: true, Handle: handler.disconnect, MapError: handler.mapError},
	}
}

func (handler *Handler) status(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Status(ctx, identity.UserID)
}

func (handler *Handler) connect(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Connect(ctx, identity.UserID)
}

func (handler *Handler) callback(ctx context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	query, err := request.QueryValues()
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	code, state := query.Get("code"), query.Get("state")
	if query.Get("error") != "" {
		code = ""
	}
	target, err := handler.service.Callback(ctx, code, state)
	if err != nil {
		return nil, err
	}
	return apigw.RawResponse{StatusCode: http.StatusFound, Headers: map[string]string{"location": target}}, nil
}

func (handler *Handler) imports(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Imports(ctx, identity.UserID)
}

func (handler *Handler) sync(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	raw := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.BadRequestError(err)
		}
		raw = decoded
	}
	var input SyncRequest
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, httpx.BadRequestError(err)
	}
	if input.WalletID != "" && !apigw.ValidUUID(input.WalletID) {
		return nil, httpx.BadRequestError(errors.New("walletId must be a UUID"))
	}
	return handler.service.Sync(ctx, identity.UserID, input)
}

func (handler *Handler) disconnect(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return nil, handler.service.Disconnect(ctx, identity.UserID)
}

func (handler *Handler) mapError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidSyncRequest):
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "Invalid Gmail synchronization limits.", err)
	case errors.Is(err, ErrWalletAccess), errors.Is(err, httpx.ErrWalletAccessDenied):
		return httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", "Wallet not found or access denied.", err)
	case errors.Is(err, ErrConnectionRequired):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Connect Gmail before synchronizing.", err)
	case errors.Is(err, ErrAuthorizationInvalid):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Gmail authorization is invalid or has been revoked.", err)
	case err != nil && isProviderError(err):
		message, messageErr := i18n.Message("gmail.provider.unavailable", "es")
		if messageErr == nil {
			return httpx.NewAPIError(http.StatusInternalServerError, "", message, err)
		}
	}
	return err
}

func isProviderError(err error) bool {
	return err != nil && errors.Is(err, errProviderUnavailable)
}
