package transfers

import "github.com/diazzzdev/bflow-serverless/internal/platform/money"

// TransferInput is the public type used by this package.
type TransferInput struct {
	FromWalletID string
	ToWalletID   string
	Amount       string
	Description  *string
	Language     string
}

// TransferResponse is the public type used by this package.
type TransferResponse struct {
	ID             string        `json:"id"`
	FromWalletID   string        `json:"fromWalletId"`
	FromWalletName string        `json:"fromWalletName"`
	ToWalletID     string        `json:"toWalletId"`
	ToWalletName   string        `json:"toWalletName"`
	Amount         money.Decimal `json:"amount"`
	Description    *string       `json:"description"`
	Status         string        `json:"status"`
}

type wallet struct {
	ID, Name, Currency, Balance string
}
