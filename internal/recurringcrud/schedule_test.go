package recurringcrud

import (
	"testing"
	"time"
)

func TestFirstExecutionDateMatchesMonolithCalendarRules(t *testing.T) {
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, start, today, frequency string
		interval                      int
		want                          string
	}{
		{name: "once remains at original date", start: "2025-01-31", today: "2025-02-01", frequency: "ONCE", interval: 1, want: "2025-01-31"},
		{name: "daily multiple", start: "2025-01-01", today: "2025-01-04", frequency: "DAILY", interval: 2, want: "2025-01-05"},
		{name: "weekly multiple", start: "2025-01-01", today: "2025-01-08", frequency: "WEEKLY", interval: 2, want: "2025-01-15"},
		{name: "monthly clamp after missed date", start: "2025-01-31", today: "2025-03-15", frequency: "MONTHLY", interval: 1, want: "2025-03-28"},
		{name: "yearly missed leap occurrence advances", start: "2024-02-29", today: "2025-03-01", frequency: "YEARLY", interval: 1, want: "2026-02-28"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start, _ := time.ParseInLocation("2006-01-02", test.start, location)
			today, _ := time.ParseInLocation("2006-01-02", test.today, location)
			got, err := firstExecutionDate(start, today, test.frequency, test.interval)
			if err != nil {
				t.Fatalf("firstExecutionDate() error = %v", err)
			}
			if got.Format("2006-01-02") != test.want {
				t.Fatalf("firstExecutionDate() = %s, want %s", got.Format("2006-01-02"), test.want)
			}
		})
	}
}
