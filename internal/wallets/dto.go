package wallets

import (
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type Wallet struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Currency     string             `json:"currency"`
	Balance      money.Decimal      `json:"balance"`
	InitialValue money.Decimal      `json:"initialValue"`
	CreatedAt    timex.InstantTime  `json:"createdAt"`
	UpdatedAt    *timex.InstantTime `json:"updatedAt"`
	Role         string             `json:"role"`
	Default      bool               `json:"defaultWallet"`
	MemberCount  int32              `json:"memberCount"`
}

type Member struct {
	ID         string            `json:"id"`
	Email      string            `json:"email"`
	Name       *string           `json:"name"`
	PictureURL *string           `json:"pictureUrl"`
	Role       string            `json:"role"`
	JoinedAt   timex.InstantTime `json:"joinedAt"`
}

type Expense struct {
	ID                     string            `json:"id"`
	Title                  string            `json:"title"`
	Description            *string           `json:"description"`
	Amount                 money.Decimal     `json:"amount"`
	Date                   string            `json:"date"`
	Category               any               `json:"category"`
	Recurring              *bool             `json:"recurring"`
	WalletID               string            `json:"walletId"`
	WalletName             string            `json:"walletName"`
	ContributorID          string            `json:"contributorId"`
	ContributorName        string            `json:"contributorName"`
	Source                 any               `json:"source"`
	CreatedAt              timex.InstantTime `json:"createdAt"`
	EditCount              any               `json:"editCount"`
	CategorizationChanges  any               `json:"categorizationChanges"`
	ConfidenceScore        any               `json:"confidenceScore"`
	RecurrencePattern      any               `json:"recurrencePattern"`
	RecurringTransactionID any               `json:"recurringTransactionId"`
	ReceiptFileID          any               `json:"receiptFileId"`
}

type Income struct {
	ID                     string            `json:"id"`
	Title                  string            `json:"title"`
	Description            *string           `json:"description"`
	Amount                 money.Decimal     `json:"amount"`
	Date                   string            `json:"date"`
	Category               any               `json:"category"`
	WalletID               string            `json:"walletId"`
	WalletName             string            `json:"walletName"`
	ContributorID          string            `json:"contributorId"`
	ContributorName        string            `json:"contributorName"`
	Source                 any               `json:"source"`
	CreatedAt              timex.InstantTime `json:"createdAt"`
	EditCount              any               `json:"editCount"`
	CategorizationChanges  any               `json:"categorizationChanges"`
	ConfidenceScore        any               `json:"confidenceScore"`
	Recurring              *bool             `json:"recurring"`
	RecurrencePattern      any               `json:"recurrencePattern"`
	RecurringTransactionID any               `json:"recurringTransactionId"`
}

type WalletInfo struct {
	LastActivity         *timex.InstantTime `json:"lastActivity"`
	HighestExpense       *string            `json:"highestExpense"`
	HighestExpenseAmount *money.Decimal     `json:"highestExpenseAmount"`
	ExpensesThisMonth    money.Decimal      `json:"expensesThisMonth"`
	Transactions         int64              `json:"transactions"`
	InitialValue         money.Decimal      `json:"initialValue"`
	Upcoming             []Upcoming         `json:"upcoming"`
}

type Upcoming struct {
	Title             string        `json:"title"`
	Amount            money.Decimal `json:"amount"`
	Type              string        `json:"type"`
	NextExecutionDate string        `json:"nextExecutionDate"`
}

type Filter struct {
	Query string
	Role  *string
	Scope *string
}

type Page[T any] struct {
	Items []T
	Total int64
}

type WalletInfoQuery struct {
	UserID   string
	WalletID string
	FirstDay time.Time
	LastDay  time.Time
	Today    time.Time
}
