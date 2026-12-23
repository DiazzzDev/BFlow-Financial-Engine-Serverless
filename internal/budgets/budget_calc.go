package budgets

import (
	"fmt"
	"math/big"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

func calculateBudget(row Row) (Budget, error) {
	amount, ok := new(big.Rat).SetString(string(row.Amount))
	if !ok || amount.Sign() <= 0 {
		return Budget{}, fmt.Errorf("budget %s has a non-positive amount", row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(row.Spent))
	if !ok {
		return Budget{}, fmt.Errorf("budget %s has an invalid spent amount", row.ID)
	}
	percentageScaled := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	percentageScaled.Quo(percentageScaled, amount)
	percentage, err := money.RoundToInt(percentageScaled, money.HalfUp)
	if err != nil {
		return Budget{}, fmt.Errorf("round budget percentage: %w", err)
	}
	percentage /= 100
	remaining := new(big.Rat).Sub(amount, spent)
	if remaining.Sign() < 0 {
		remaining.SetInt64(0)
	}
	return budgetWithStatus(row, percentage, remaining), nil
}

func budgetWithStatus(row Row, percentage int, remaining *big.Rat) Budget {
	status := "OK"
	if percentage >= 100 {
		status = "EXCEEDED"
	} else if percentage >= row.ThresholdCritical {
		status = "CRITICAL"
	} else if percentage >= row.ThresholdWarning {
		status = "WARNING"
	}
	return Budget{
		ID: row.ID, WalletID: row.WalletID, WalletName: row.WalletName,
		CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		Scope: row.Scope, Period: row.Period, StartDate: row.StartDate,
		BudgetLimit: row.Amount, Spent: row.Spent,
		Remaining: money.Decimal(remaining.FloatString(2)), Percentage: percentage,
		Status: status, ThresholdWarning: row.ThresholdWarning,
		ThresholdCritical: row.ThresholdCritical,
		CreatedAt:         timeInstant(row.CreatedAt), UpdatedAt: timeInstant(row.UpdatedAt),
	}
}
