package dashboard

import (
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type repositoryError struct {
	operation string
	cause     error
}

func (err *repositoryError) Error() string { return fmt.Sprintf("%s: %v", err.operation, err.cause) }
func (err *repositoryError) Unwrap() error { return err.cause }

type calculationError struct {
	operation string
	cause     error
}

func (err *calculationError) Error() string { return fmt.Sprintf("%s: %v", err.operation, err.cause) }
func (err *calculationError) Unwrap() error { return err.cause }

type walletAccessError struct{ cause error }

func (err *walletAccessError) Error() string { return err.cause.Error() }
func (err *walletAccessError) Unwrap() error { return err.cause }

func dashboardError(err error) error {
	var apiError *httpx.APIError
	if errors.As(err, &apiError) {
		return err
	}
	var validationError *apigw.ValidationError
	if errors.As(err, &validationError) {
		return httpx.BadRequestError(err)
	}
	var accessError *walletAccessError
	if errors.As(err, &accessError) {
		if errors.Is(accessError.cause, authz.ErrWalletMembership) {
			return httpx.ErrWalletAccessDenied
		}
		return httpx.InternalError("check dashboard wallet membership", accessError)
	}
	var queryError *repositoryError
	if errors.As(err, &queryError) {
		return httpx.InternalError(queryError.operation, err)
	}
	var calcError *calculationError
	if errors.As(err, &calcError) {
		return httpx.InternalError(calcError.operation, err)
	}
	if errors.Is(err, authz.ErrUserNotFound) || errors.Is(err, authz.ErrAccountNotActive) {
		return err
	}
	return httpx.InternalError("handle dashboard request", err)
}
