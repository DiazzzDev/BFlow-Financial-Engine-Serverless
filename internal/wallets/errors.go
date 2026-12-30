package wallets

import (
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// ErrWalletNotAccessible identifies an error condition reported by this package.
var ErrWalletNotAccessible = errors.New("wallet is not accessible")

// ErrWalletOwnerOnly identifies an error condition reported by this package.
var ErrWalletOwnerOnly = errors.New("only wallet owners can update the wallet")

// ErrWalletOwnerAction identifies an error condition reported by this package.
var ErrWalletOwnerAction = errors.New("only wallet owners can manage members")

// ErrWalletMemberNotFound identifies an error condition reported by this package.
var ErrWalletMemberNotFound = errors.New("wallet member not found")

// ErrWalletNotMember identifies an error condition reported by this package.
var ErrWalletNotMember = errors.New("requester is not a wallet member")

// ErrWalletOwnerCannotBeRemoved identifies an error condition reported by this package.
var ErrWalletOwnerCannotBeRemoved = errors.New("wallet owner cannot be removed")

// ErrWalletOwnerCannotLeave identifies an error condition reported by this package.
var ErrWalletOwnerCannotLeave = errors.New("wallet owner cannot leave")

type repositoryError struct {
	operation string
	cause     error
}

func (err *repositoryError) Error() string {
	return fmt.Sprintf("%s: %v", err.operation, err.cause)
}

func (err *repositoryError) Unwrap() error {
	return err.cause
}

type invalidSortError struct {
	cause error
}

func (err *invalidSortError) Error() string {
	return err.cause.Error()
}

func (err *invalidSortError) Unwrap() error {
	return err.cause
}

type operationError struct {
	operation string
	cause     error
}

func (err *operationError) Error() string {
	return fmt.Sprintf("%s: %v", err.operation, err.cause)
}

func (err *operationError) Unwrap() error {
	return err.cause
}

type accessStage int

const (
	resolveUserStage accessStage = iota
	checkWalletMembershipStage
)

type accessError struct {
	stage accessStage
	cause error
}

func (err *accessError) Error() string {
	return err.cause.Error()
}

func (err *accessError) Unwrap() error {
	return err.cause
}

func walletError(fallback string) apigw.ErrorMapper {
	return func(err error) error {
		var apiError *httpx.APIError
		if errors.As(err, &apiError) {
			return err
		}
		var accessErr *accessError
		if errors.As(err, &accessErr) {
			return mapWalletAccessError(accessErr)
		}
		var validationErr *apigw.ValidationError
		if errors.As(err, &validationErr) {
			return httpx.BadRequestError(err)
		}
		if errors.Is(err, ErrWalletNotAccessible) {
			return fmt.Errorf("%w: %w", httpx.ErrWalletDenied, err)
		}
		if errors.Is(err, httpx.ErrWalletDenied) {
			return err
		}
		var sortErr *invalidSortError
		if errors.As(err, &sortErr) {
			return httpx.BadRequestError(err)
		}
		var operationErr *operationError
		if errors.As(err, &operationErr) {
			return httpx.InternalError(operationErr.operation, err)
		}
		var repositoryErr *repositoryError
		if errors.As(err, &repositoryErr) {
			return httpx.InternalError(repositoryErr.operation, err)
		}
		if errors.Is(err, authz.ErrUserNotFound) || errors.Is(err, authz.ErrAccountNotActive) {
			return err
		}
		return httpx.InternalError(fallback, err)
	}
}

func mapWalletAccessError(err *accessError) error {
	switch err.stage {
	case resolveUserStage:
		if errors.Is(err.cause, authz.ErrUserNotFound) || errors.Is(err.cause, authz.ErrAccountNotActive) {
			return err.cause
		}
		return httpx.InternalError("resolve read authorization", err.cause)
	default:
		if errors.Is(err.cause, authz.ErrWalletMembership) {
			return fmt.Errorf("%w: %w", httpx.ErrWalletDenied, err.cause)
		}
		return httpx.InternalError("check wallet membership", err.cause)
	}
}
