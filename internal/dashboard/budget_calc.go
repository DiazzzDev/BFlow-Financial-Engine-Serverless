package dashboard

import (
	"fmt"
	"math/big"
	"sort"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

func calculateBudget(row BudgetRow) (BudgetHealth, error) {
	amount, ok := new(big.Rat).SetString(string(row.Amount))
	if !ok || amount.Sign() <= 0 {
		return BudgetHealth{}, fmt.Errorf("budget %s has a non-positive amount", row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(row.Spent))
	if !ok {
		return BudgetHealth{}, fmt.Errorf("budget %s has an invalid spent amount", row.ID)
	}
	scaled := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	scaled.Quo(scaled, amount)
	rounded, err := money.RoundToInt(scaled, money.HalfUp)
	if err != nil {
		return BudgetHealth{}, fmt.Errorf("round budget percentage: %w", err)
	}
	percentage := rounded / 100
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
	return BudgetHealth{
		ID: row.ID, UpdatedAt: timex.InstantTime(row.UpdatedAt),
		Status: status, Currency: row.Currency, BudgetLimit: row.Amount,
		Spent: row.Spent, Remaining: money.Decimal(remaining.FloatString(2)),
		Percentage: percentage, WalletName: row.WalletName, CategoryName: row.CategoryName,
	}, nil
}

func budgetPeriodEnd(start time.Time, period string) (time.Time, error) {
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

func displayBudgetName(row BudgetRow) string {
	switch {
	case row.WalletName != nil && row.CategoryName != nil:
		return *row.WalletName + " · " + *row.CategoryName
	case row.WalletName != nil:
		return *row.WalletName
	case row.CategoryName != nil:
		return *row.CategoryName
	default:
		return "Budget"
	}
}

func sortBudgetHealth(items []BudgetHealth) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Percentage != items[j].Percentage {
			return items[i].Percentage > items[j].Percentage
		}
		return time.Time(items[i].UpdatedAt).After(time.Time(items[j].UpdatedAt))
	})
}
