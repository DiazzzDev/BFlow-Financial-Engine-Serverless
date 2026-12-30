package budgets

import "github.com/diazzzdev/bflow-serverless/internal/platform/money"

// BudgetWriteInput is the public type used by this package.
type BudgetWriteInput struct {
	Amount            money.Decimal
	Period            string
	StartDate         string
	ThresholdWarning  int
	ThresholdCritical int
	Scope             string
	WalletID          *string
	CategoryID        *string
	Currency          string
}
