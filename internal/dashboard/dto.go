package dashboard

import (
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// Balance is the public type used by this package.
type Balance struct {
	Total                     money.Decimal `json:"total"`
	PercentageChangeLastMonth *float64      `json:"percentageChangeLastMonth"`
	MonthIncome               money.Decimal `json:"monthIncome"`
	MonthExpenses             money.Decimal `json:"monthExpenses"`
}

// Averages is the public type used by this package.
type Averages struct {
	AverageIncome                     money.Decimal `json:"averageIncome"`
	IncomePercentageChangeLastMonth   float64       `json:"incomePercentageChangeLastMonth"`
	AverageExpenses                   money.Decimal `json:"averageExpenses"`
	ExpensesPercentageChangeLastMonth float64       `json:"expensesPercentageChangeLastMonth"`
}

// RecentActivity is the public type used by this package.
type RecentActivity struct {
	ID            string            `json:"id"`
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	Description   *string           `json:"description"`
	Date          string            `json:"date"`
	CreatedAt     timex.InstantTime `json:"createdAt"`
	Amount        money.Decimal     `json:"amount"`
	Currency      string            `json:"currency"`
	WalletName    string            `json:"walletName"`
	Source        *string           `json:"source"`
	CategoryIcon  *string           `json:"categoryIcon"`
	CategoryColor *string           `json:"categoryColor"`
}

// BudgetHealth is the public type used by this package.
type BudgetHealth struct {
	ID           string            `json:"id"`
	DisplayName  string            `json:"displayName"`
	UpdatedAt    timex.InstantTime `json:"updatedAt"`
	Status       string            `json:"status"`
	Currency     string            `json:"currency"`
	BudgetLimit  money.Decimal     `json:"budgetLimit"`
	Spent        money.Decimal     `json:"spent"`
	Remaining    money.Decimal     `json:"remaining"`
	Percentage   int               `json:"percentage"`
	WalletName   *string           `json:"walletName"`
	CategoryName *string           `json:"categoryName"`
}

// RecentFilter is the public type used by this package.
type RecentFilter struct {
	Type    string
	Pattern string
	Limit   int
}

// BalanceTotals is the public type used by this package.
type BalanceTotals struct {
	Total    money.Decimal
	Income   money.Decimal
	Expenses money.Decimal
}

// AverageTotals is the public type used by this package.
type AverageTotals struct {
	IncomeThisMonth    money.Decimal
	IncomeLastMonth    money.Decimal
	IncomeYearToDate   money.Decimal
	ExpensesThisMonth  money.Decimal
	ExpensesLastMonth  money.Decimal
	ExpensesYearToDate money.Decimal
}

// MonthRange is the public type used by this package.
type MonthRange struct {
	Start time.Time
	End   time.Time
}

// AverageRanges is the public type used by this package.
type AverageRanges struct {
	Current    MonthRange
	Previous   MonthRange
	YearToDate MonthRange
}

// BudgetRow is the public type used by this package.
type BudgetRow struct {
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
	Spent             money.Decimal
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
