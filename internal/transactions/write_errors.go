package transactions

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

var (
	// ErrWriteNotFound identifies an error condition reported by this package.
	ErrWriteNotFound = errors.New("financial transaction not found")
	// ErrCategoryNotFound indicates that the requested category does not exist.
	ErrCategoryNotFound = errors.New("category not found")
	// ErrWalletNotFound indicates that the requested wallet does not exist.
	ErrWalletNotFound = errors.New("wallet not found")
	// ErrCategoryType indicates that the category does not match the transaction type.
	ErrCategoryType = errors.New("financial transaction category has wrong type")
	// ErrRecurrenceNeeded indicates that a recurring transaction needs a pattern.
	ErrRecurrenceNeeded = errors.New("recurrence pattern is required")
	// ErrNoOwnedWallet indicates that the user has no owned wallet.
	ErrNoOwnedWallet = errors.New("user has no owned wallet")
)

type categoryTypeError struct {
	actual   string
	kind     string
	language string
}

func mapQuickWriteError(err error, language string) error {
	key := ""
	switch {
	case errors.Is(err, ErrNoOwnedWallet):
		key = "noWalletFound"
	case errors.Is(err, ErrWalletNotFound):
		key = "wallet.notFound"
	default:
		return mapWriteDomainError(err, "")
	}
	message, messageErr := i18n.Message(key, language)
	if messageErr != nil {
		return fmt.Errorf("resolve quick transaction error message: %w", messageErr)
	}
	return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, err)
}

func (err categoryTypeError) Error() string {
	return "financial transaction category has wrong type: " + err.actual
}
func (err categoryTypeError) Is(target error) bool { return target == ErrCategoryType }

func mapWriteDomainError(err error, kind string) error {
	switch {
	case errors.Is(err, ErrWriteNotFound):
		message := "Income not found."
		if kind == "expense" {
			message = "Expense not found."
		}
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, err)
	case errors.Is(err, ErrCategoryNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Category not found.", err)
	case errors.Is(err, ErrWalletNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Wallet not found.", err)
	case errors.Is(err, ErrCategoryType):
		return err
	case errors.Is(err, ErrRecurrenceNeeded):
		return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "recurrencePattern is required when recurring=true.", err)
	default:
		return err
	}
}
