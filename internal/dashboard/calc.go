package dashboard

import (
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

func currentMonthRange(now time.Time) (MonthRange, error) {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return MonthRange{}, err
	}
	start, today := timex.BusinessMonthRange(now, location)
	return MonthRange{Start: start, End: today}, nil
}

func averageRanges(now time.Time) (AverageRanges, int, error) {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return AverageRanges{}, 0, err
	}
	start, today := timex.BusinessMonthRange(now, location)
	previousStart := start.AddDate(0, -1, 0)
	previousEnd := start.AddDate(0, 0, -1)
	yearStart := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, location)
	return AverageRanges{
		Current:    MonthRange{Start: start, End: today},
		Previous:   MonthRange{Start: previousStart, End: previousEnd},
		YearToDate: MonthRange{Start: yearStart, End: today},
	}, int(today.Month()), nil
}

func buildBalance(totals BalanceTotals, walletID *string) (Balance, error) {
	result := Balance{
		Total: totals.Total, MonthIncome: totals.Income, MonthExpenses: totals.Expenses,
	}
	if walletID != nil {
		return result, nil
	}
	current, err := decimalRat(totals.Total)
	if err != nil {
		return Balance{}, fmt.Errorf("parse dashboard balance: %w", err)
	}
	income, err := decimalRat(totals.Income)
	if err != nil {
		return Balance{}, fmt.Errorf("parse dashboard income: %w", err)
	}
	expenses, err := decimalRat(totals.Expenses)
	if err != nil {
		return Balance{}, fmt.Errorf("parse dashboard expenses: %w", err)
	}
	previous := new(big.Rat).Sub(current, income)
	previous.Add(previous, expenses)
	change, err := percentageChange(previous, current)
	if err != nil {
		return Balance{}, fmt.Errorf("calculate dashboard balance change: %w", err)
	}
	result.PercentageChangeLastMonth = &change
	return result, nil
}

func buildAverages(totals AverageTotals, monthsElapsed int) (Averages, error) {
	incomeAverage, err := roundDecimalHalfEven(totals.IncomeYearToDate, monthsElapsed)
	if err != nil {
		return Averages{}, fmt.Errorf("calculate dashboard income average: %w", err)
	}
	expenseAverage, err := roundDecimalHalfEven(totals.ExpensesYearToDate, monthsElapsed)
	if err != nil {
		return Averages{}, fmt.Errorf("calculate dashboard expense average: %w", err)
	}
	incomeChange, err := dashboardPercentageChange(totals.IncomeLastMonth, totals.IncomeThisMonth)
	if err != nil {
		return Averages{}, fmt.Errorf("calculate dashboard income change: %w", err)
	}
	expenseChange, err := dashboardPercentageChange(totals.ExpensesLastMonth, totals.ExpensesThisMonth)
	if err != nil {
		return Averages{}, fmt.Errorf("calculate dashboard expense change: %w", err)
	}
	return Averages{
		AverageIncome: incomeAverage, IncomePercentageChangeLastMonth: incomeChange,
		AverageExpenses: expenseAverage, ExpensesPercentageChangeLastMonth: expenseChange,
	}, nil
}

func decimalRat(value money.Decimal) (*big.Rat, error) {
	rational, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return nil, fmt.Errorf("invalid decimal amount %q", value)
	}
	return rational, nil
}

func dashboardPercentageChange(previous, current money.Decimal) (float64, error) {
	prev, err := decimalRat(previous)
	if err != nil {
		return 0, err
	}
	curr, err := decimalRat(current)
	if err != nil {
		return 0, err
	}
	return percentageChange(prev, curr)
}

func percentageChange(previous, current *big.Rat) (float64, error) {
	if previous.Sign() == 0 {
		if current.Sign() > 0 {
			return 100, nil
		}
		return 0, nil
	}
	delta := new(big.Rat).Sub(current, previous)
	delta.Mul(delta, big.NewRat(100, 1))
	if previous.Sign() < 0 {
		previous = new(big.Rat).Neg(previous)
	}
	delta.Quo(delta, previous)
	rounded, err := money.Round(delta, 2, money.HalfEven)
	if err != nil {
		return 0, err
	}
	result, ok := new(big.Rat).SetString(string(rounded))
	if !ok {
		return 0, fmt.Errorf("parse rounded percentage change %q", rounded)
	}
	value, _ := result.Float64()
	return value, nil
}

func roundDecimalHalfEven(value money.Decimal, divisor int) (money.Decimal, error) {
	if divisor <= 0 {
		return "", fmt.Errorf("divisor must be positive")
	}
	rational, err := decimalRat(value)
	if err != nil {
		return "", err
	}
	result, err := money.Divide(rational, divisor, 2, money.HalfEven)
	if err != nil {
		return "", err
	}
	return result, nil
}
