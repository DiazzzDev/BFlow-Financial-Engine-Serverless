package readapi

import (
	"context"
	"fmt"
	"math/big"
	"time"
)

func (h *Handler) budgetDetail(ctx context.Context, path, userID string, row budgetRow, base budgetResponse) (budgetDetailResponse, error) {
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("load business timezone: %w", err)
	}
	current := time.Now().In(location)
	today := time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, location)
	start, err := time.ParseInLocation("2006-01-02", row.StartDate, location)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("parse budget start date: %w", err)
	}
	end, err := budgetPeriodEnd(start, row.Period)
	if err != nil {
		return budgetDetailResponse{}, err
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
	totalPeriodDays := int(end.Sub(start).Hours()/24) + 1

	aggregateRows, err := h.db.Query(ctx, `
		SELECT e.date::text, sum(e.amount)::text, count(*)::int
		FROM expenses e
		WHERE e.date BETWEEN $1::date AND $2::date
		  AND (
		      ($3 = 'WALLET' AND e.wallet_id = $4::uuid)
		      OR ($3 = 'WALLET_CATEGORY'
		          AND e.wallet_id = $4::uuid
		          AND e.category_id = $5::uuid)
		      OR ($3 = 'CATEGORY_GLOBAL'
		          AND e.category_id = $5::uuid
		          AND e.wallet_id IN (
		              SELECT wallet_id FROM wallet_users WHERE user_id = $6::uuid
		          ))
		  )
		GROUP BY e.date
		ORDER BY e.date ASC
	`, start.Format("2006-01-02"), rangeEnd.Format("2006-01-02"),
		row.Scope, row.WalletID, row.CategoryID, userID)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("query budget period totals: %w", err)
	}
	dailyAmounts := make(map[string]decimalNumber)
	transactionCount := 0
	for aggregateRows.Next() {
		var date string
		var amount decimalNumber
		var count int
		if err := aggregateRows.Scan(&date, &amount, &count); err != nil {
			aggregateRows.Close()
			return budgetDetailResponse{}, fmt.Errorf("scan budget period total: %w", err)
		}
		dailyAmounts[date] = amount
		transactionCount += count
	}
	if err := aggregateRows.Err(); err != nil {
		aggregateRows.Close()
		return budgetDetailResponse{}, fmt.Errorf("iterate budget period totals: %w", err)
	}
	aggregateRows.Close()

	trend := make([]spendingTrendPoint, 0, daysElapsed)
	cumulative := new(big.Rat)
	for day := 0; day < daysElapsed; day++ {
		date := start.AddDate(0, 0, day)
		dateText := date.Format("2006-01-02")
		if amount, ok := dailyAmounts[dateText]; ok {
			if err := addDecimal(cumulative, amount); err != nil {
				return budgetDetailResponse{}, err
			}
		}
		trend = append(trend, spendingTrendPoint{
			DayIndex:         day + 1,
			Date:             dateText,
			CumulativeAmount: decimalNumber(cumulative.FloatString(2)),
		})
	}

	recentRows, err := h.db.Query(ctx, `
		SELECT e.id::text, e.title, e.date::text, e.amount::text
		FROM expenses e
		WHERE e.date BETWEEN $1::date AND $2::date
		  AND (
		      ($3 = 'WALLET' AND e.wallet_id = $4::uuid)
		      OR ($3 = 'WALLET_CATEGORY'
		          AND e.wallet_id = $4::uuid
		          AND e.category_id = $5::uuid)
		      OR ($3 = 'CATEGORY_GLOBAL'
		          AND e.category_id = $5::uuid
		          AND e.wallet_id IN (
		              SELECT wallet_id FROM wallet_users WHERE user_id = $6::uuid
		          ))
		  )
		ORDER BY e.date DESC, e.created_at DESC
		LIMIT 5
	`, start.Format("2006-01-02"), rangeEnd.Format("2006-01-02"),
		row.Scope, row.WalletID, row.CategoryID, userID)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("query recent budget activity: %w", err)
	}
	defer recentRows.Close()
	recent := make([]budgetRecentItem, 0)
	for recentRows.Next() {
		var item budgetRecentItem
		if err := recentRows.Scan(&item.ID, &item.Description, &item.Date, &item.Amount); err != nil {
			return budgetDetailResponse{}, fmt.Errorf("scan recent budget activity: %w", err)
		}
		recent = append(recent, item)
	}
	if err := recentRows.Err(); err != nil {
		return budgetDetailResponse{}, fmt.Errorf("iterate recent budget activity: %w", err)
	}

	spent, ok := new(big.Rat).SetString(string(base.Spent))
	if !ok {
		return budgetDetailResponse{}, fmt.Errorf("budget %s has invalid spent value", row.ID)
	}
	averageDailyText, err := roundDecimalHalfUp(spent, daysElapsed, 2)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("calculate average daily spend: %w", err)
	}
	averageDaily := decimalNumber(averageDailyText)
	projectedRemainingText, err := multiplyDecimal(averageDaily, daysLeft)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("calculate projected remaining spend: %w", err)
	}
	projectedRemaining := decimalNumber(projectedRemainingText)
	projectedTotalText, err := multiplyDecimal(averageDaily, totalPeriodDays)
	if err != nil {
		return budgetDetailResponse{}, fmt.Errorf("calculate projected total spend: %w", err)
	}
	projectedTotal := decimalNumber(projectedTotalText)
	amount, ok := new(big.Rat).SetString(string(base.BudgetLimit))
	if !ok {
		return budgetDetailResponse{}, fmt.Errorf("budget %s has invalid amount", row.ID)
	}
	spentAmount, ok := new(big.Rat).SetString(string(base.Spent))
	if !ok {
		return budgetDetailResponse{}, fmt.Errorf("budget %s has invalid spent value", row.ID)
	}
	remaining := new(big.Rat).Sub(amount, spentAmount)

	return budgetDetailResponse{
		ID: row.ID, WalletID: row.WalletID, WalletName: row.WalletName,
		Currency: row.Currency, CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		Scope: row.Scope, Period: row.Period, Status: base.Status,
		StartDate: row.StartDate, EndDate: end.Format("2006-01-02"),
		DaysLeft: daysLeft, DaysElapsed: daysElapsed,
		BudgetLimit: base.BudgetLimit, Spent: base.Spent,
		Remaining:               decimalNumber(remaining.FloatString(2)),
		Percentage:              float64(base.Percentage),
		ThresholdWarning:        row.ThresholdWarning,
		ThresholdCritical:       row.ThresholdCritical,
		TransactionCount:        transactionCount,
		AverageDailySpend:       &averageDaily,
		ProjectedRemainingSpend: &projectedRemaining,
		ProjectedTotal:          &projectedTotal,
		SpendingTrend:           trend,
		RecentActivity:          recent,
	}, nil
}

func budgetPeriodEnd(start time.Time, period string) (time.Time, error) {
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

func roundDecimalHalfUp(value *big.Rat, divisor, scale int) (string, error) {
	if divisor <= 0 {
		return "", fmt.Errorf("divisor must be positive")
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(factor))
	scaled.Quo(scaled, big.NewRat(int64(divisor), 1))
	rounded := roundRationalHalfUp(scaled)
	return new(big.Rat).SetFrac(big.NewInt(int64(rounded)), factor).FloatString(scale), nil
}

func multiplyDecimal(value decimalNumber, multiplier int) (string, error) {
	rational, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return "", fmt.Errorf("invalid decimal amount %q", value)
	}
	return new(big.Rat).Mul(rational, big.NewRat(int64(multiplier), 1)).FloatString(2), nil
}
