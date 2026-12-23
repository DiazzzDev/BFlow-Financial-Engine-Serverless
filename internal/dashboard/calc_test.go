package dashboard

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

func TestBudgetPeriodEndUsesMonolithCalendarRules(t *testing.T) {
	tests := []struct {
		start, period, want string
	}{
		{"2026-01-31", "DAILY", "2026-02-01"},
		{"2025-12-31", "WEEKLY", "2026-01-07"},
		{"2025-01-31", "MONTHLY", "2025-02-28"},
		{"2024-01-31", "MONTHLY", "2024-02-29"},
		{"2025-03-31", "MONTHLY", "2025-04-30"},
		{"2025-12-31", "MONTHLY", "2026-01-31"},
		{"2024-02-29", "YEARLY", "2025-02-28"},
	}
	for _, test := range tests {
		t.Run(test.start+"/"+test.period, func(t *testing.T) {
			start, err := time.Parse("2006-01-02", test.start)
			if err != nil {
				t.Fatal(err)
			}
			got, err := budgetPeriodEnd(start, test.period)
			if err != nil {
				t.Fatalf("budgetPeriodEnd() error = %v", err)
			}
			if got.Format("2006-01-02") != test.want {
				t.Fatalf("budgetPeriodEnd() = %s, want %s", got.Format("2006-01-02"), test.want)
			}
		})
	}
}

func TestCalculateBudgetUsesHalfUpAndChecksRange(t *testing.T) {
	tests := []struct {
		name  string
		spent money.Decimal
		want  int
		err   error
	}{
		{name: "negative half up", spent: "-0.01995", want: -2},
		{name: "integer range", spent: "92233720368547758.08", err: money.ErrOutOfRange},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			row := BudgetRow{ID: "budget-test", Amount: "1.00", Spent: test.spent}
			got, err := calculateBudget(row)
			if !errors.Is(err, test.err) {
				t.Fatalf("calculateBudget() error = %v, want %v", err, test.err)
			}
			if err == nil && got.Percentage != test.want {
				t.Fatalf("calculateBudget() percentage = %d, want %d", got.Percentage, test.want)
			}
		})
	}
}

func TestBuildBalanceOmitsWalletPercentage(t *testing.T) {
	walletID := "wallet-1"
	result, err := buildBalance(BalanceTotals{Total: "100", Income: "10", Expenses: "5"}, &walletID)
	if err != nil {
		t.Fatalf("buildBalance() error = %v", err)
	}
	if result.PercentageChangeLastMonth != nil {
		t.Fatalf("wallet percentage = %v, want nil", *result.PercentageChangeLastMonth)
	}
	result, err = buildBalance(BalanceTotals{Total: "100", Income: "10", Expenses: "5"}, nil)
	if err != nil {
		t.Fatalf("buildBalance() error = %v", err)
	}
	if result.PercentageChangeLastMonth == nil || *result.PercentageChangeLastMonth != 5.26 {
		t.Fatalf("global percentage = %v, want 5.26", result.PercentageChangeLastMonth)
	}
}

func TestParseRecentFilterDefaultsClampsAndTruncatesRunes(t *testing.T) {
	got, err := parseRecentFilter(url.Values{"query": {strings.Repeat("界", 101)}, "limit": {"80"}})
	if err != nil {
		t.Fatalf("parseRecentFilter() error = %v", err)
	}
	if got.Type != "ALL" || got.Limit != 50 || len([]rune(got.Pattern)) != 102 {
		t.Fatalf("parseRecentFilter() = %#v", got)
	}
	if !strings.HasPrefix(got.Pattern, "%") || !strings.HasSuffix(got.Pattern, "%") {
		t.Fatalf("pattern = %q, want percent-wrapped query", got.Pattern)
	}
}
