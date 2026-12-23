package readapi

import (
	"testing"
	"time"
)

func TestDashboardBudgetPeriodEndUsesMonolithCalendarRules(t *testing.T) {
	tests := []struct {
		start, period, want string
	}{
		{start: "2025-01-31", period: "MONTHLY", want: "2025-02-28"},
		{start: "2024-02-29", period: "YEARLY", want: "2025-02-28"},
		{start: "2025-12-31", period: "WEEKLY", want: "2026-01-07"},
		{start: "2026-01-31", period: "DAILY", want: "2026-02-01"},
	}
	for _, test := range tests {
		start, err := time.Parse("2006-01-02", test.start)
		if err != nil {
			t.Fatal(err)
		}
		got, err := dashboardBudgetPeriodEnd(start, test.period)
		if err != nil {
			t.Fatalf("dashboardBudgetPeriodEnd() error = %v", err)
		}
		if got.Format("2006-01-02") != test.want {
			t.Errorf("dashboard period end = %s, want %s", got.Format("2006-01-02"), test.want)
		}
	}
}
