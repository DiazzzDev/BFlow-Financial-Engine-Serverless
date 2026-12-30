package transfers

import (
	"errors"
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

var (
	// ErrTransferWalletDenied identifies an error condition reported by this package.
	ErrTransferWalletDenied = errors.New("transfer wallet access denied")
	// ErrTransferNotFound indicates the transfer is missing or belongs to another user.
	ErrTransferNotFound = errors.New("transfer not found or not authorized")
	// ErrOriginWalletNotFound indicates that the source wallet does not exist.
	ErrOriginWalletNotFound = errors.New("origin wallet not found")
	// ErrTargetWalletNotFound indicates that the destination wallet does not exist.
	ErrTargetWalletNotFound = errors.New("target wallet not found")
	// ErrTransferSameWallet indicates that both sides of a transfer use one wallet.
	ErrTransferSameWallet = errors.New("transfer uses the same wallet")
	// ErrCurrencyMismatch indicates that the wallets use different currencies.
	ErrCurrencyMismatch = errors.New("wallet currency mismatch")
	// ErrInsufficientBalance indicates that a wallet cannot fund the transfer.
	ErrInsufficientBalance = errors.New("insufficient transfer balance")
)

func mapError(err error, language string) error {
	status, code, key := http.StatusConflict, "CONFLICT", ""
	switch {
	case errors.Is(err, ErrTransferWalletDenied):
		key = "wallet.accessDenied"
		status, code = http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, ErrOriginWalletNotFound):
		key, status, code = "wallet.origin.notFound", http.StatusNotFound, "RESOURCE_NOT_FOUND"
	case errors.Is(err, ErrTargetWalletNotFound):
		key, status, code = "wallet.target.notFound", http.StatusNotFound, "RESOURCE_NOT_FOUND"
	case errors.Is(err, ErrTransferSameWallet):
		key = "transfer.sameWallet"
	case errors.Is(err, ErrCurrencyMismatch):
		key = "transfer.currencyMismatch"
	case errors.Is(err, ErrInsufficientBalance):
		key = "wallet.balance.insufficientForAdjustment"
	default:
		return err
	}
	message, messageErr := i18n.Message(key, language)
	if messageErr != nil {
		return messageErr
	}
	return httpx.NewAPIError(status, code, message, err)
}
