package budgets

import (
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type Budget struct {
	ID                string            `json:"id"`
	WalletID          *string           `json:"walletId"`
	WalletName        *string           `json:"walletName"`
	Currency          string            `json:"currency,omitempty"`
	CategoryID        *string           `json:"categoryId"`
	CategoryName      *string           `json:"categoryName"`
	Scope             string            `json:"scope"`
	Period            string            `json:"period"`
	StartDate         string            `json:"startDate"`
	BudgetLimit       money.Decimal     `json:"budgetLimit"`
	Spent             money.Decimal     `json:"spent"`
	Remaining         money.Decimal     `json:"remaining"`
	Percentage        int               `json:"percentage"`
	Status            string            `json:"status"`
	ThresholdWarning  int               `json:"thresholdWarning"`
	ThresholdCritical int               `json:"thresholdCritical"`
	CreatedAt         timex.InstantTime `json:"createdAt,omitempty"`
	UpdatedAt         timex.InstantTime `json:"updatedAt,omitempty"`
}

type ListItem struct {
	ID                string            `json:"id"`
	WalletID          *string           `json:"walletId"`
	WalletName        *string           `json:"walletName"`
	CategoryID        *string           `json:"categoryId"`
	CategoryName      *string           `json:"categoryName"`
	Scope             string            `json:"scope"`
	Period            string            `json:"period"`
	StartDate         string            `json:"startDate"`
	BudgetLimit       money.Decimal     `json:"budgetLimit"`
	Spent             *money.Decimal    `json:"spent"`
	Remaining         *money.Decimal    `json:"remaining"`
	Percentage        *int              `json:"percentage"`
	Status            string            `json:"status"`
	ThresholdWarning  int               `json:"thresholdWarning"`
	ThresholdCritical int               `json:"thresholdCritical"`
	CreatedAt         timex.InstantTime `json:"createdAt"`
	UpdatedAt         timex.InstantTime `json:"updatedAt"`
}

type Detail struct {
	ID                      string               `json:"id"`
	WalletID                *string              `json:"walletId"`
	WalletName              *string              `json:"walletName"`
	Currency                string               `json:"currency"`
	CategoryID              *string              `json:"categoryId"`
	CategoryName            *string              `json:"categoryName"`
	Scope                   string               `json:"scope"`
	Period                  string               `json:"period"`
	Status                  string               `json:"status"`
	StartDate               string               `json:"startDate"`
	EndDate                 string               `json:"endDate"`
	DaysLeft                int                  `json:"daysLeft"`
	DaysElapsed             int                  `json:"daysElapsed"`
	BudgetLimit             money.Decimal        `json:"budgetLimit"`
	Spent                   money.Decimal        `json:"spent"`
	Remaining               money.Decimal        `json:"remaining"`
	Percentage              float64              `json:"percentage"`
	ThresholdWarning        int                  `json:"thresholdWarning"`
	ThresholdCritical       int                  `json:"thresholdCritical"`
	TransactionCount        int                  `json:"transactionCount"`
	AverageDailySpend       *money.Decimal       `json:"averageDailySpend"`
	ProjectedRemainingSpend *money.Decimal       `json:"projectedRemainingSpend"`
	ProjectedTotal          *money.Decimal       `json:"projectedTotal"`
	SpendingTrend           []SpendingTrendPoint `json:"spendingTrend"`
	RecentActivity          []RecentActivityItem `json:"recentActivity"`
}

type Summary struct {
	Total          int           `json:"total"`
	OK             int           `json:"ok"`
	Warning        int           `json:"warning"`
	Critical       int           `json:"critical"`
	Exceeded       int           `json:"exceeded"`
	TotalBudget    money.Decimal `json:"totalBudget"`
	TotalSpent     money.Decimal `json:"totalSpent"`
	TotalRemaining money.Decimal `json:"totalRemaining"`
	HighestUsage   *Budget       `json:"highestUsage"`
}

type SpendingTrendPoint struct {
	DayIndex         int           `json:"dayIndex"`
	Date             string        `json:"date"`
	CumulativeAmount money.Decimal `json:"cumulativeAmount"`
}

type RecentActivityItem struct {
	ID          string        `json:"id"`
	Description string        `json:"description"`
	Date        string        `json:"date"`
	Amount      money.Decimal `json:"amount"`
}

type Row struct {
	ID                string
	WalletID          *string
	WalletName        *string
	CategoryID        *string
	CategoryName      *string
	Scope             string
	Period            string
	StartDate         string
	Amount            money.Decimal
	Currency          string
	ThresholdWarning  int
	ThresholdCritical int
	LastAlertStatus   string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Spent             money.Decimal
}

type Filter struct {
	Query      string
	WalletID   *string
	CategoryID *string
	Scope      *string
	Period     *string
	Status     *string
}

type Page struct {
	Items []ListItem
	Total int64
}

type Activity struct {
	DailyAmounts     map[string]money.Decimal
	TransactionCount int
	Recent           []RecentActivityItem
}

type DetailRequest struct {
	Row      Row
	Base     Budget
	Activity Activity
	Today    time.Time
}

func timeInstant(value time.Time) timex.InstantTime {
	return timex.InstantTime(value)
}

func decimalPointer(value money.Decimal) *money.Decimal {
	return &value
}

func budgetMetadata(row Row) ListItem {
	return ListItem{
		ID: row.ID, WalletID: row.WalletID, WalletName: row.WalletName,
		CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		Scope: row.Scope, Period: row.Period, StartDate: row.StartDate,
		BudgetLimit: row.Amount, Status: row.LastAlertStatus,
		ThresholdWarning: row.ThresholdWarning, ThresholdCritical: row.ThresholdCritical,
		CreatedAt: timeInstant(row.CreatedAt), UpdatedAt: timeInstant(row.UpdatedAt),
	}
}
