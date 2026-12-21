package readapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
)

type Domain string

const (
	DashboardDomain    Domain = "dashboard"
	WalletsDomain      Domain = "wallets"
	TransactionsDomain Domain = "transactions"
	BudgetsDomain      Domain = "budgets"
)

type Handler struct {
	db     pg.Queryer
	domain Domain
	logger *slog.Logger
}

func NewHandler(db pg.Queryer, domain Domain, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{db: db, domain: domain, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, request events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	normalized := apigw.Normalize(request)
	identity, err := apigw.Chain(
		apigw.RequireMethod(http.MethodGet),
		apigw.RequireClaims(),
	)(ctx, normalized, apigw.Identity{})
	if err != nil {
		if errors.Is(err, apigw.ErrMethodNotAllowed) {
			return h.writeError(http.StatusMethodNotAllowed, "Method not allowed", normalized.Path, "")
		}
		return h.writeError(http.StatusUnauthorized, "Unauthorized", normalized.Path, "UNAUTHORIZED")
	}

	handler, ok := routeTables[h.domain][normalized.RouteKey]
	if ok {
		return handler(h, ctx, normalized, identity)
	}

	return h.writeError(http.StatusNotFound, "Endpoint not found", normalized.Path, "RESOURCE_NOT_FOUND")
}

func (h *Handler) success(path, message string, data any) (events.APIGatewayV2HTTPResponse, error) {
	return httpx.JSON(http.StatusOK, httpx.Success(message, data, path))
}

func (h *Handler) successLocalized(path, key string, data any, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return h.internalError(path, "resolve localized response message", err)
	}
	return h.success(path, message, data)
}

func (h *Handler) writeAuthzError(err error, path string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	switch {
	case errors.Is(err, authz.ErrUserNotFound):
		return h.writeError(http.StatusNotFound, "User not found", path, "RESOURCE_NOT_FOUND")
	case errors.Is(err, authz.ErrAccountNotActive):
		message, messageErr := i18n.Message("user.accountNotActive", i18n.Language(headers))
		if messageErr != nil {
			return h.internalError(path, "resolve localized authorization message", messageErr)
		}
		return h.writeError(http.StatusConflict, message, path, "CONFLICT")
	default:
		return h.internalError(path, "resolve read authorization", err)
	}
}

func (h *Handler) walletDenied(path string, headers map[string]string, walletAccessCode bool) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message("wallet.accessDenied", i18n.Language(headers))
	if err != nil {
		return h.internalError(path, "resolve localized wallet authorization message", err)
	}
	code := "FORBIDDEN"
	if walletAccessCode {
		code = "WALLET_ACCESS_DENIED"
	}
	return h.writeError(http.StatusForbidden, message, path, code)
}

func (h *Handler) badRequest(path string, cause error) (events.APIGatewayV2HTTPResponse, error) {
	h.logger.Warn("invalid read API request", "domain", h.domain, "path", path, "error", cause)
	return h.writeError(http.StatusBadRequest, "Bad request", path, "BAD_REQUEST")
}

func (h *Handler) writeError(status int, message, path, code string) (events.APIGatewayV2HTTPResponse, error) {
	return httpx.JSON(status, httpx.Failure(message, path, code))
}

func (h *Handler) internalError(path, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	h.logger.Error("read API request failed", "domain", h.domain, "operation", operation, "path", path, "error", err)
	return h.writeError(http.StatusInternalServerError, "Internal server error", path, "INTERNAL_SERVER_ERROR")
}

func queryInt(values url.Values, key string, fallback int) (int, error) {
	raw := values.Get(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return value, nil
}
