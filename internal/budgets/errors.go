package budgets

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// ErrBudgetNotFound identifies an error condition reported by this package.
var ErrBudgetNotFound = errors.New("budget not found")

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

type invalidSortError struct{ cause error }

func (err *invalidSortError) Error() string { return err.cause.Error() }
func (err *invalidSortError) Unwrap() error { return err.cause }

type accessStage int

const (
	resolveUserStage accessStage = iota
	checkWalletMembershipStage
	checkBudgetOwnerStage
)

type accessError struct {
	stage accessStage
	cause error
}

func (err *accessError) Error() string { return err.cause.Error() }
func (err *accessError) Unwrap() error { return err.cause }

func budgetError(fallback string) apigw.ErrorMapper {
	return func(err error) error {
		var apiError *httpx.APIError
		if errors.As(err, &apiError) {
			return err
		}
		var accessErr *accessError
		if errors.As(err, &accessErr) {
			return mapAccessError(accessErr)
		}
		var validationErr *apigw.ValidationError
		if errors.As(err, &validationErr) {
			return httpx.BadRequestError(err)
		}
		if errors.Is(err, ErrBudgetNotFound) {
			return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Budget not found", err)
		}
		var sortErr *invalidSortError
		if errors.As(err, &sortErr) {
			return httpx.BadRequestError(err)
		}
		var queryErr *repositoryError
		if errors.As(err, &queryErr) {
			return httpx.InternalError(queryErr.operation, err)
		}
		var calcErr *calculationError
		if errors.As(err, &calcErr) {
			return httpx.InternalError(calcErr.operation, err)
		}
		if errors.Is(err, authz.ErrUserNotFound) || errors.Is(err, authz.ErrAccountNotActive) {
			return err
		}
		return httpx.InternalError(fallback, err)
	}
}

func mapAccessError(err *accessError) error {
	switch err.stage {
	case resolveUserStage:
		if errors.Is(err.cause, authz.ErrUserNotFound) || errors.Is(err.cause, authz.ErrAccountNotActive) {
			return err.cause
		}
		return httpx.InternalError("resolve read authorization", err.cause)
	case checkWalletMembershipStage:
		if errors.Is(err.cause, authz.ErrWalletMembership) {
			return httpx.NewAPIError(http.StatusForbidden, "WALLET_ACCESS_DENIED", "You do not have access to this wallet", err.cause)
		}
		return httpx.InternalError("check budget wallet membership", err.cause)
	default:
		if errors.Is(err.cause, ErrBudgetNotFound) {
			return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Budget not found", err.cause)
		}
		return httpx.InternalError("check budget ownership", err.cause)
	}
}
