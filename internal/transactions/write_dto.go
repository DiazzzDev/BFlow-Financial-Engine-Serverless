package transactions

import (
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

// WriteInput is the public type used by this package.
type WriteInput struct {
	Title             string
	Description       *string
	Amount            string
	Date              string
	WalletID          string
	CategoryID        *string
	Source            string
	Language          string
	Recurring         bool
	RecurrencePattern *string
}

// QuickWriteInput is the public type used by this package.
type QuickWriteInput struct {
	Amount   string
	Language string
}

// CategoryWriteResponse is the public type used by this package.
type CategoryWriteResponse struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Icon  *string `json:"icon"`
	Color *string `json:"color"`
}

// WriteResponse is the public type used by this package.
type WriteResponse struct {
	Kind                   string                 `json:"-"`
	Quick                  bool                   `json:"-"`
	ID                     string                 `json:"id"`
	Title                  string                 `json:"title"`
	Description            *string                `json:"description"`
	Amount                 money.Decimal          `json:"amount"`
	Date                   string                 `json:"date"`
	Category               *CategoryWriteResponse `json:"category"`
	Recurring              *bool                  `json:"recurring"`
	WalletID               string                 `json:"walletId"`
	WalletName             string                 `json:"walletName"`
	ContributorID          string                 `json:"contributorId"`
	ContributorName        string                 `json:"contributorName"`
	Source                 string                 `json:"source"`
	CreatedAt              time.Time              `json:"createdAt"`
	EditCount              int                    `json:"editCount"`
	CategorizationChanges  int                    `json:"categorizationChanges"`
	ConfidenceScore        *float64               `json:"confidenceScore"`
	RecurrencePattern      *string                `json:"recurrencePattern"`
	RecurringTransactionID *string                `json:"recurringTransactionId"`
	ReceiptFileID          *string                `json:"receiptFileId,omitempty"`
}
