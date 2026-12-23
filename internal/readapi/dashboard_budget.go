package readapi

import (
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type budgetResponse struct {
	BudgetLimit decimalNumber
	Spent       decimalNumber
	Remaining   decimalNumber
	Percentage  int
	Status      string
}

type budgetRow struct {
	ID                string
	WalletID          *string
	WalletName        *string
	CategoryID        *string
	CategoryName      *string
	Scope             string
	Period            string
	StartDate         string
	Amount            decimalNumber
	Currency          string
	ThresholdWarning  int
	ThresholdCritical int
	LastAlertStatus   string
	Spent             decimalNumber
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func dashboardBudgetPeriodEnd(start time.Time, period string) (time.Time, error) {
	switch period {
	case "DAILY":
		return start.AddDate(0, 0, 1), nil
	case "WEEKLY":
		return start.AddDate(0, 0, 7), nil
	case "MONTHLY":
		return timex.AddMonthsClamped(start, 1), nil
	case "YEARLY":
		return timex.AddYearsClamped(start, 1), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported budget period %q", period)
	}
}

func calculateBudget(row budgetRow) (budgetResponse, error) {
	amount, ok := new(big.Rat).SetString(string(row.Amount))
	if !ok || amount.Sign() <= 0 {
		return budgetResponse{}, fmt.Errorf("budget %s has a non-positive amount", row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(row.Spent))
	if !ok {
		return budgetResponse{}, fmt.Errorf("budget %s has an invalid spent amount", row.ID)
	}
	percentageScaled := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	percentageScaled.Quo(percentageScaled, amount)
	roundedPercentage, err := money.RoundToInt(percentageScaled, money.HalfUp)
	if err != nil {
		return budgetResponse{}, fmt.Errorf("round budget percentage: %w", err)
	}
	percentage := roundedPercentage / 100
	remaining := new(big.Rat).Sub(amount, spent)
	if remaining.Sign() < 0 {
		remaining.SetInt64(0)
	}
	status := "OK"
	if percentage >= 100 {
		status = "EXCEEDED"
	} else if percentage >= row.ThresholdCritical {
		status = "CRITICAL"
	} else if percentage >= row.ThresholdWarning {
		status = "WARNING"
	}
	return budgetResponse{
		BudgetLimit: row.Amount, Spent: row.Spent,
		Remaining: decimalNumber(remaining.FloatString(2)), Percentage: percentage,
		Status: status,
	}, nil
}
