package httpx

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

var (
	ErrUnmapped           = errors.New("HTTP error is not a typed API error")
	ErrUserNotFound       = errors.New("user not found")
	ErrAccountNotActive   = errors.New("user account is not active")
	ErrWalletDenied       = errors.New("wallet access denied")
	ErrWalletAccessDenied = errors.New("wallet access denied")
)

type APIError struct {
	statusCode int
	code       string
	message    string
	operation  string
	cause      error
	errors     any
}

func ValidationFailure(message string, details any) *APIError {
	return &APIError{statusCode: http.StatusBadRequest, code: "VALIDATION_ERROR", message: message, errors: details}
}

func NewAPIError(statusCode int, code, message string, cause error) *APIError {
	return &APIError{statusCode: statusCode, code: code, message: message, cause: cause}
}

func (err *APIError) Error() string {
	if err.cause == nil {
		return err.message
	}
	return fmt.Sprintf("%s: %v", err.message, err.cause)
}

func (err *APIError) Unwrap() error {
	return err.cause
}

func (err *APIError) StatusCode() int {
	return err.statusCode
}

func (err *APIError) Operation() string {
	return err.operation
}

func InternalError(operation string, cause error) *APIError {
	return &APIError{
		statusCode: http.StatusInternalServerError,
		code:       "INTERNAL_SERVER_ERROR",
		message:    "Internal server error",
		operation:  operation,
		cause:      cause,
	}
}

func BadRequestError(cause error) *APIError {
	return &APIError{
		statusCode: http.StatusBadRequest,
		code:       "BAD_REQUEST",
		message:    "Bad request",
		cause:      cause,
	}
}

func AuthorizationError(err error, headers map[string]string) (*APIError, bool, error) {
	switch {
	case errors.Is(err, ErrUserNotFound):
		return NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "User not found", err), true, nil
	case errors.Is(err, ErrAccountNotActive):
		message, messageErr := i18n.Message("user.accountNotActive", i18n.Language(headers))
		if messageErr != nil {
			return nil, true, fmt.Errorf("resolve localized authorization message: %w", messageErr)
		}
		return NewAPIError(http.StatusConflict, "CONFLICT", message, err), true, nil
	case errors.Is(err, ErrWalletDenied):
		message, messageErr := i18n.Message("wallet.accessDenied", i18n.Language(headers))
		if messageErr != nil {
			return nil, true, fmt.Errorf("resolve localized wallet authorization message: %w", messageErr)
		}
		return NewAPIError(http.StatusForbidden, "FORBIDDEN", message, err), true, nil
	case errors.Is(err, ErrWalletAccessDenied):
		message, messageErr := i18n.Message("wallet.accessDenied", i18n.Language(headers))
		if messageErr != nil {
			return nil, true, fmt.Errorf("resolve localized wallet authorization message: %w", messageErr)
		}
		return NewAPIError(http.StatusForbidden, "WALLET_ACCESS_DENIED", message, err), true, nil
	default:
		return nil, false, nil
	}
}

func ErrorResponse(err error, path string) (events.APIGatewayV2HTTPResponse, error) {
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError == nil {
		return events.APIGatewayV2HTTPResponse{}, ErrUnmapped
	}
	envelope := Failure(apiError.message, path, apiError.code)
	envelope.Errors = apiError.errors
	response, err := JSON(apiError.statusCode, envelope)
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, fmt.Errorf("marshal typed HTTP error response: %w", err)
	}
	return response, nil
}
