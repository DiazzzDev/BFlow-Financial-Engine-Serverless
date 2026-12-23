package budgets

import (
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

type PeriodWindow struct {
	End         time.Time
	RangeEnd    time.Time
	DaysLeft    int
	DaysElapsed int
	TotalDays   int
}

type Projection struct {
	AverageDailySpend       money.Decimal
	ProjectedRemainingSpend money.Decimal
	ProjectedTotal          money.Decimal
}

func periodEnd(start time.Time, period string) (time.Time, error) {
	switch period {
	case "DAILY":
		return start.AddDate(0, 0, 1), nil
	case "WEEKLY":
		return start.AddDate(0, 0, 7), nil
	case "MONTHLY":
		year, month, day := start.Date()
		firstNext := time.Date(year, month+1, 1, 0, 0, 0, 0, start.Location())
		lastDay := firstNext.AddDate(0, 0, -1).Day()
		if day > lastDay {
			day = lastDay
		}
		return time.Date(year, month+1, day, 0, 0, 0, 0, start.Location()), nil
	case "YEARLY":
		year, month, day := start.Date()
		nextYear := time.Date(year+1, month, day, 0, 0, 0, 0, start.Location())
		if nextYear.Month() != month {
			nextYear = time.Date(year+1, month+1, 0, 0, 0, 0, 0, start.Location())
		}
		return nextYear, nil
	default:
		return time.Time{}, fmt.Errorf("unsupported budget period %q", period)
	}
}

func periodWindow(today, start time.Time, period string) (PeriodWindow, error) {
	end, err := periodEnd(start, period)
	if err != nil {
		return PeriodWindow{}, err
	}
	rangeEnd := today
	if today.Before(start) {
		rangeEnd = start
	} else if today.After(end) {
		rangeEnd = end
	}
	daysLeft := 0
	if today.Before(end) {
		daysLeft = int(end.Sub(today).Hours() / 24)
	}
	daysElapsed := int(rangeEnd.Sub(start).Hours()/24) + 1
	if daysElapsed < 1 {
		daysElapsed = 1
	}
	totalDays := int(end.Sub(start).Hours()/24) + 1
	return PeriodWindow{
		End: end, RangeEnd: rangeEnd, DaysLeft: daysLeft,
		DaysElapsed: daysElapsed, TotalDays: totalDays,
	}, nil
}

func buildTrend(dailyAmounts map[string]money.Decimal, start, rangeEnd time.Time) ([]SpendingTrendPoint, error) {
	totalDays := int(rangeEnd.Sub(start).Hours()/24) + 1
	trend := make([]SpendingTrendPoint, 0, totalDays)
	cumulative := new(big.Rat)
	for day := 0; day < totalDays; day++ {
		date := start.AddDate(0, 0, day)
		if amount, exists := dailyAmounts[date.Format("2006-01-02")]; exists {
			parsed, ok := new(big.Rat).SetString(string(amount))
			if !ok {
				return nil, fmt.Errorf("invalid daily budget amount %q", amount)
			}
			cumulative.Add(cumulative, parsed)
		}
		trend = append(trend, SpendingTrendPoint{
			DayIndex: day + 1, Date: date.Format("2006-01-02"),
			CumulativeAmount: money.Decimal(cumulative.FloatString(2)),
		})
	}
	return trend, nil
}

func project(spent money.Decimal, daysElapsed, daysLeft, totalDays int) (Projection, error) {
	value, ok := new(big.Rat).SetString(string(spent))
	if !ok {
		return Projection{}, fmt.Errorf("invalid spent value %q", spent)
	}
	average, err := money.Divide(value, daysElapsed, 2, money.HalfUp)
	if err != nil {
		return Projection{}, err
	}
	averageRat, ok := new(big.Rat).SetString(string(average))
	if !ok {
		return Projection{}, fmt.Errorf("invalid average daily spend %q", average)
	}
	return Projection{
		AverageDailySpend: average,
		ProjectedRemainingSpend: money.Decimal(new(big.Rat).Mul(
			averageRat, big.NewRat(int64(daysLeft), 1),
		).FloatString(2)),
		ProjectedTotal: money.Decimal(new(big.Rat).Mul(
			averageRat, big.NewRat(int64(totalDays), 1),
		).FloatString(2)),
	}, nil
}

func buildDetail(request DetailRequest) (Detail, error) {
	start, err := time.ParseInLocation("2006-01-02", request.Row.StartDate, request.Today.Location())
	if err != nil {
		return Detail{}, fmt.Errorf("parse budget start date: %w", err)
	}
	window, err := periodWindow(request.Today, start, request.Row.Period)
	if err != nil {
		return Detail{}, err
	}
	trend, err := buildTrend(request.Activity.DailyAmounts, start, window.RangeEnd)
	if err != nil {
		return Detail{}, err
	}
	projection, err := project(request.Base.Spent, window.DaysElapsed, window.DaysLeft, window.TotalDays)
	if err != nil {
		return Detail{}, fmt.Errorf("calculate budget projection: %w", err)
	}
	amount, ok := new(big.Rat).SetString(string(request.Base.BudgetLimit))
	if !ok {
		return Detail{}, fmt.Errorf("budget %s has invalid amount", request.Row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(request.Base.Spent))
	if !ok {
		return Detail{}, fmt.Errorf("budget %s has invalid spent value", request.Row.ID)
	}
	remaining := new(big.Rat).Sub(amount, spent)
	currency := request.Row.Currency
	if request.Row.WalletID != nil && request.Base.Currency != "" {
		currency = request.Base.Currency
	}
	return Detail{
		ID: request.Row.ID, WalletID: request.Row.WalletID, WalletName: request.Row.WalletName,
		Currency: currency, CategoryID: request.Row.CategoryID, CategoryName: request.Row.CategoryName,
		Scope: request.Row.Scope, Period: request.Row.Period, Status: request.Base.Status,
		StartDate: request.Row.StartDate, EndDate: window.End.Format("2006-01-02"),
		DaysLeft: window.DaysLeft, DaysElapsed: window.DaysElapsed,
		BudgetLimit: request.Base.BudgetLimit, Spent: request.Base.Spent,
		Remaining: money.Decimal(remaining.FloatString(2)), Percentage: float64(request.Base.Percentage),
		ThresholdWarning: request.Row.ThresholdWarning, ThresholdCritical: request.Row.ThresholdCritical,
		TransactionCount:        request.Activity.TransactionCount,
		AverageDailySpend:       decimalPointer(projection.AverageDailySpend),
		ProjectedRemainingSpend: decimalPointer(projection.ProjectedRemainingSpend),
		ProjectedTotal:          decimalPointer(projection.ProjectedTotal),
		SpendingTrend:           trend, RecentActivity: request.Activity.Recent,
	}, nil
}
