package timex

import (
	"testing"
	"time"
)

func TestAddMonthsClampedMatchesLocalDatePlusMonths(t *testing.T) {
	tests := []struct {
		name, start, want string
	}{
		{name: "January 29 non-leap", start: "2025-01-29", want: "2025-02-28"},
		{name: "January 29 leap", start: "2024-01-29", want: "2024-02-29"},
		{name: "January 30 non-leap", start: "2025-01-30", want: "2025-02-28"},
		{name: "January 30 leap", start: "2024-01-30", want: "2024-02-29"},
		{name: "January 31 non-leap", start: "2025-01-31", want: "2025-02-28"},
		{name: "January 31 leap", start: "2024-01-31", want: "2024-02-29"},
		{name: "March 31", start: "2025-03-31", want: "2025-04-30"},
		{name: "May 31", start: "2025-05-31", want: "2025-06-30"},
		{name: "August 31", start: "2025-08-31", want: "2025-09-30"},
		{name: "October 31", start: "2025-10-31", want: "2025-11-30"},
		{name: "December to January", start: "2025-12-31", want: "2026-01-31"},
		{name: "December day 29", start: "2025-12-29", want: "2026-01-29"},
		{name: "leap February to March", start: "2024-02-29", want: "2024-03-29"},
		{name: "February to March", start: "2025-02-28", want: "2025-03-28"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := AddMonthsClamped(calendarDate(test.start), 1)
			if got.Format("2006-01-02") != test.want {
				t.Fatalf("AddMonthsClamped() = %s, want %s", got.Format("2006-01-02"), test.want)
			}
		})
	}
}

func TestAddYearsClampedMatchesLocalDatePlusYears(t *testing.T) {
	tests := []struct{ start, want string }{
		{start: "2024-02-29", want: "2025-02-28"},
		{start: "2023-02-28", want: "2024-02-28"},
		{start: "2025-12-31", want: "2026-12-31"},
		{start: "2025-01-31", want: "2026-01-31"},
	}
	for _, test := range tests {
		got := AddYearsClamped(calendarDate(test.start), 1)
		if got.Format("2006-01-02") != test.want {
			t.Errorf("AddYearsClamped(%s) = %s, want %s", test.start, got.Format("2006-01-02"), test.want)
		}
	}
}

func calendarDate(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}
	return parsed
}
