package transactions

import (
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// Transaction is the public type used by this package.
type Transaction struct {
	ID                    string            `json:"id"`
	Type                  string            `json:"type"`
	Title                 string            `json:"title"`
	Description           *string           `json:"description"`
	Amount                money.Decimal     `json:"amount"`
	Date                  timex.InstantTime `json:"date"`
	WalletID              string            `json:"walletId"`
	WalletName            string            `json:"walletName"`
	CounterpartWalletID   *string           `json:"counterpartWalletId"`
	CounterpartWalletName *string           `json:"counterpartWalletName"`
	CategoryID            *string           `json:"categoryId"`
	CategoryName          *string           `json:"categoryName"`
	CategoryIcon          *string           `json:"categoryIcon"`
	CategoryColor         *string           `json:"categoryColor"`
	ContributorID         string            `json:"contributorId"`
	ContributorName       *string           `json:"contributorName"`
	ContributorEmail      *string           `json:"contributorEmail"`
	ContributorPictureURL *string           `json:"contributorPictureUrl"`
	Status                *string           `json:"status"`
	Source                *string           `json:"source"`
}

// Page is the public type used by this package.
type Page struct {
	Items []Transaction
	Total int64
}

// Filters is the public type used by this package.
type Filters struct {
	QueryPattern    *string
	Type            *string
	ContributorIDs  *string
	HasContributors bool
	CategoryIDs     *string
	HasCategories   bool
	DateFrom        *string
	DateTo          *string
	DateFromInstant *string
	DateToExclusive *string
	FilterWalletID  *string
	MinimumAmount   *string
	MaximumAmount   *string
}

// ListRequest is the public type used by this package.
type ListRequest struct {
	UserID   string
	WalletID string
	Global   bool
	Page     paging.Request
	Filters  Filters
}
