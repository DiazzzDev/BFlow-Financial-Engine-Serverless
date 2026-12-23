package budgets

import (
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

func TestPeriodEnd(t *testing.T) {
	tests := []struct {
		name, start, period, want string
		changes                   bool
	}{
		{name: "daily crosses month", start: "2026-01-31", period: "DAILY", want: "2026-02-01"},
		{name: "weekly crosses year", start: "2025-12-31", period: "WEEKLY", want: "2026-01-07"},
		{name: "monthly day 29 clamps", start: "2025-01-29", period: "MONTHLY", want: "2025-02-28", changes: true},
		{name: "monthly day 29 in leap year", start: "2024-01-29", period: "MONTHLY", want: "2024-02-29"},
		{name: "monthly day 30 clamps", start: "2025-01-30", period: "MONTHLY", want: "2025-02-28", changes: true},
		{name: "monthly day 30 in leap year", start: "2024-01-30", period: "MONTHLY", want: "2024-02-29", changes: true},
		{name: "monthly day 31 clamps", start: "2025-01-31", period: "MONTHLY", want: "2025-02-28", changes: true},
		{name: "monthly day 31 in leap year", start: "2024-01-31", period: "MONTHLY", want: "2024-02-29", changes: true},
		{name: "monthly March 31", start: "2025-03-31", period: "MONTHLY", want: "2025-04-30", changes: true},
		{name: "monthly May 31", start: "2025-05-31", period: "MONTHLY", want: "2025-06-30", changes: true},
		{name: "monthly August 31", start: "2025-08-31", period: "MONTHLY", want: "2025-09-30", changes: true},
		{name: "monthly October 31", start: "2025-10-31", period: "MONTHLY", want: "2025-11-30", changes: true},
		{name: "monthly December to January", start: "2025-12-31", period: "MONTHLY", want: "2026-01-31"},
		{name: "monthly December day 29", start: "2025-12-29", period: "MONTHLY", want: "2026-01-29"},
		{name: "monthly December day 30", start: "2025-12-30", period: "MONTHLY", want: "2026-01-30"},
		{name: "monthly leap February to March", start: "2024-02-29", period: "MONTHLY", want: "2024-03-29"},
		{name: "monthly April day 30", start: "2025-04-30", period: "MONTHLY", want: "2025-05-30"},
		{name: "yearly leap day clamps", start: "2024-02-29", period: "YEARLY", want: "2025-02-28"},
		{name: "yearly December stays same date", start: "2025-12-31", period: "YEARLY", want: "2026-12-31"},
	}
	changedCases := 0
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := date(test.start)
			got, err := periodEnd(start, test.period)
			if err != nil {
				t.Fatalf("periodEnd() error = %v", err)
			}
			gotDate := got.Format("2006-01-02")
			if gotDate != test.want {
				t.Fatalf("periodEnd() = %s, want %s", gotDate, test.want)
			}
			legacyDate := legacyPeriodEnd(start, test.period).Format("2006-01-02")
			if (legacyDate != gotDate) != test.changes {
				t.Fatalf("legacy period end = %s, result changed=%t; want changed=%t", legacyDate, legacyDate != gotDate, test.changes)
			}
			if test.changes {
				changedCases++
			}
		})
	}
	if changedCases != 9 {
		t.Fatalf("period-end behavior changes = %d, want 9 audited cases", changedCases)
	}
}

func legacyPeriodEnd(start time.Time, period string) time.Time {
	switch period {
	case "DAILY":
		return start.AddDate(0, 0, 1)
	case "WEEKLY":
		return start.AddDate(0, 0, 7)
	case "MONTHLY":
		year, month, day := start.Date()
		firstNext := time.Date(year, month+1, 1, 0, 0, 0, 0, start.Location())
		if day > firstNext.AddDate(0, 0, -1).Day() {
			day = firstNext.AddDate(0, 0, -1).Day()
		}
		return time.Date(year, month+1, day, 0, 0, 0, 0, start.Location())
	case "YEARLY":
		year, month, day := start.Date()
		end := time.Date(year+1, month, day, 0, 0, 0, 0, start.Location())
		if end.Month() != month {
			return time.Date(year+1, month+1, 0, 0, 0, 0, 0, start.Location())
		}
		return end
	default:
		return time.Time{}
	}
}

func TestPeriodWindowBoundsAndInclusiveDays(t *testing.T) {
	tests := []struct {
		name                  string
		today, start, period  string
		wantEnd, wantRangeEnd string
		wantLeft, wantElapsed int
		wantTotal             int
	}{
		{name: "future start bounds at start", today: "2026-06-01", start: "2026-06-04", period: "WEEKLY", wantEnd: "2026-06-11", wantRangeEnd: "2026-06-04", wantLeft: 10, wantElapsed: 1, wantTotal: 8},
		{name: "active period includes today", today: "2026-06-06", start: "2026-06-04", period: "WEEKLY", wantEnd: "2026-06-11", wantRangeEnd: "2026-06-06", wantLeft: 5, wantElapsed: 3, wantTotal: 8},
		{name: "expired period caps at end", today: "2026-06-20", start: "2026-06-04", period: "WEEKLY", wantEnd: "2026-06-11", wantRangeEnd: "2026-06-11", wantLeft: 0, wantElapsed: 8, wantTotal: 8},
		{name: "monthly start remains the stored date", today: "2025-02-01", start: "2025-01-31", period: "MONTHLY", wantEnd: "2025-02-28", wantRangeEnd: "2025-02-01", wantLeft: 27, wantElapsed: 2, wantTotal: 29},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := periodWindow(date(test.today), date(test.start), test.period)
			if err != nil {
				t.Fatalf("periodWindow() error = %v", err)
			}
			if got.End.Format("2006-01-02") != test.wantEnd || got.RangeEnd.Format("2006-01-02") != test.wantRangeEnd ||
				got.DaysLeft != test.wantLeft || got.DaysElapsed != test.wantElapsed || got.TotalDays != test.wantTotal {
				t.Fatalf("periodWindow() = %+v", got)
			}
		})
	}
}

func TestBuildTrendIncludesEmptyDatesAndAccumulates(t *testing.T) {
	got, err := buildTrend(map[string]money.Decimal{
		"2026-06-01": "10.00", "2026-06-03": "2.25",
	}, date("2026-06-01"), date("2026-06-03"))
	if err != nil {
		t.Fatalf("buildTrend() error = %v", err)
	}
	want := []SpendingTrendPoint{
		{DayIndex: 1, Date: "2026-06-01", CumulativeAmount: "10.00"},
		{DayIndex: 2, Date: "2026-06-02", CumulativeAmount: "10.00"},
		{DayIndex: 3, Date: "2026-06-03", CumulativeAmount: "12.25"},
	}
	if len(got) != len(want) {
		t.Fatalf("buildTrend() length = %d, want %d", len(got), len(want))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("buildTrend()[%d] = %+v, want %+v", index, got[index], want[index])
		}
	}
}

func TestProjectUsesHalfUpAverageAndPeriodDays(t *testing.T) {
	tests := []struct {
		name, spent                           string
		elapsed, left, total                  int
		wantAverage, wantRemaining, wantTotal string
	}{
		{name: "third rounds before multiplying", spent: "1.00", elapsed: 3, left: 2, total: 3, wantAverage: "0.33", wantRemaining: "0.66", wantTotal: "0.99"},
		{name: "half up positive", spent: "0.01", elapsed: 2, left: 1, total: 2, wantAverage: "0.01", wantRemaining: "0.01", wantTotal: "0.02"},
		{name: "half up negative", spent: "-0.01", elapsed: 2, left: 1, total: 2, wantAverage: "-0.01", wantRemaining: "-0.01", wantTotal: "-0.02"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := project(money.Decimal(test.spent), test.elapsed, test.left, test.total)
			if err != nil {
				t.Fatalf("project() error = %v", err)
			}
			if string(got.AverageDailySpend) != test.wantAverage ||
				string(got.ProjectedRemainingSpend) != test.wantRemaining ||
				string(got.ProjectedTotal) != test.wantTotal {
				t.Fatalf("project() = %+v", got)
			}
		})
	}
}

func TestBuildDetailUsesPeriodProjectionAndUnclampedDetailRemaining(t *testing.T) {
	row := Row{ID: "budget-1", Scope: "WALLET", Period: "WEEKLY", StartDate: "2026-06-01", Amount: "5.00", Currency: "USD"}
	base := Budget{BudgetLimit: "5.00", Spent: "7.00", Percentage: 140, Status: "EXCEEDED"}
	detail, err := buildDetail(DetailRequest{
		Row: row, Base: base, Today: date("2026-06-03"),
		Activity: Activity{DailyAmounts: map[string]money.Decimal{"2026-06-01": "2.00", "2026-06-03": "5.00"}, TransactionCount: 2, Recent: []RecentActivityItem{}},
	})
	if err != nil {
		t.Fatalf("buildDetail() error = %v", err)
	}
	if detail.Remaining != "-2.00" || detail.DaysElapsed != 3 || detail.DaysLeft != 5 || detail.TransactionCount != 2 || len(detail.SpendingTrend) != 3 {
		t.Fatalf("buildDetail() = %+v", detail)
	}
}

func TestCalculateBudgetMatchesMonolithPercentageAndClamp(t *testing.T) {
	tests := []struct {
		name, amount, spent string
		wantPercentage      int
		wantRemaining       string
		wantStatus          string
	}{
		{name: "negative half up truncates after rounding hundredths", amount: "1.00", spent: "-0.01995", wantPercentage: -2, wantRemaining: "1.02", wantStatus: "OK"},
		{name: "overspend clamps list remaining", amount: "10.00", spent: "12.00", wantPercentage: 120, wantRemaining: "0.00", wantStatus: "EXCEEDED"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := calculateBudget(Row{ID: "budget", Amount: money.Decimal(test.amount), Spent: money.Decimal(test.spent), ThresholdWarning: 50, ThresholdCritical: 75})
			if err != nil {
				t.Fatalf("calculateBudget() error = %v", err)
			}
			if got.Percentage != test.wantPercentage || string(got.Remaining) != test.wantRemaining || got.Status != test.wantStatus {
				t.Fatalf("calculateBudget() = %+v", got)
			}
		})
	}
}

func date(value string) time.Time {
	return mustParseDate(value)
}

func mustParseDate(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}
	return parsed
}
