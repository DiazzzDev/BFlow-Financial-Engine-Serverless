package wallets

import (
	"errors"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

func (handler *Handler) walletAccessError(path string, headers map[string]string, err error) (events.APIGatewayV2HTTPResponse, error) {
	var accessErr *accessError
	if !errors.As(err, &accessErr) {
		return handler.internalError(path, "authorize wallet", err)
	}
	switch accessErr.stage {
	case resolveUserStage:
		return handler.authorizationError(path, headers, accessErr.cause)
	case validateWalletStage:
		return handler.badRequest(path, accessErr.cause)
	default:
		if errors.Is(accessErr.cause, authz.ErrWalletMembership) {
			return handler.walletDenied(path, headers)
		}
		return handler.internalError(path, "check wallet membership", accessErr.cause)
	}
}

func (handler *Handler) authorizationError(path string, headers map[string]string, err error) (events.APIGatewayV2HTTPResponse, error) {
	switch {
	case errors.Is(err, authz.ErrUserNotFound):
		return handler.writeError(http.StatusNotFound, "User not found", path, "RESOURCE_NOT_FOUND")
	case errors.Is(err, authz.ErrAccountNotActive):
		message, messageErr := i18n.Message("user.accountNotActive", i18n.Language(headers))
		if messageErr != nil {
			return handler.internalError(path, "resolve localized authorization message", messageErr)
		}
		return handler.writeError(http.StatusConflict, message, path, "CONFLICT")
	default:
		return handler.internalError(path, "resolve read authorization", err)
	}
}

func (handler *Handler) walletDenied(path string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message("wallet.accessDenied", i18n.Language(headers))
	if err != nil {
		return handler.internalError(path, "resolve localized wallet authorization message", err)
	}
	return handler.writeError(http.StatusForbidden, message, path, "FORBIDDEN")
}

func (handler *Handler) dataError(path string, headers map[string]string, fallback string, err error) (events.APIGatewayV2HTTPResponse, error) {
	if errors.Is(err, ErrWalletNotAccessible) {
		return handler.walletDenied(path, headers)
	}
	var sortErr *invalidSortError
	if errors.As(err, &sortErr) {
		return handler.badRequest(path, sortErr.cause)
	}
	var operationErr *operationError
	if errors.As(err, &operationErr) {
		return handler.internalError(path, operationErr.operation, err)
	}
	var repositoryErr *repositoryError
	if errors.As(err, &repositoryErr) {
		return handler.internalError(path, repositoryErr.operation, err)
	}
	return handler.internalError(path, fallback, err)
}

func (handler *Handler) success(path string, headers map[string]string, key string, data any) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return handler.internalError(path, "resolve localized response message", err)
	}
	return httpx.JSON(http.StatusOK, httpx.Success(message, data, path))
}

func (handler *Handler) badRequest(path string, cause error) (events.APIGatewayV2HTTPResponse, error) {
	handler.logger.Warn("invalid read API request", "domain", "wallets", "path", path, "error", cause)
	return handler.writeError(http.StatusBadRequest, "Bad request", path, "BAD_REQUEST")
}

func (handler *Handler) writeError(status int, message, path, code string) (events.APIGatewayV2HTTPResponse, error) {
	return httpx.JSON(status, httpx.Failure(message, path, code))
}

func (handler *Handler) internalError(path, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	handler.logger.Error("read API request failed", "domain", "wallets", "operation", operation, "path", path, "error", err)
	return handler.writeError(http.StatusInternalServerError, "Internal server error", path, "INTERNAL_SERVER_ERROR")
}
