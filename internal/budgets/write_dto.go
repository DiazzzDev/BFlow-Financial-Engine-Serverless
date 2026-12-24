package budgets

import "github.com/diazzzdev/bflow-serverless/internal/platform/money"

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
