package recurring

import (
	"testing"
	"time"
)

func TestAdvance(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		today     string
		frequency string
		interval  int
		end       string
		wantNext  string
		wantOn    bool
		wantErr   bool
	}{
		{name: "once deactivates", current: "2026-12-01", today: "2026-12-03", frequency: "ONCE", wantNext: "2026-12-01"},
		{name: "daily", current: "2026-12-03", today: "2026-12-03", frequency: "DAILY", interval: 1, wantNext: "2026-12-04", wantOn: true},
		{name: "weekly interval", current: "2026-12-01", today: "2026-12-01", frequency: "WEEKLY", interval: 2, wantNext: "2026-12-15", wantOn: true},
		{name: "monthly clamps and catches up", current: "2026-01-31", today: "2026-02-28", frequency: "MONTHLY", interval: 1, wantNext: "2026-03-28", wantOn: true},
		{name: "yearly leap day clamps", current: "2024-02-29", today: "2024-02-29", frequency: "YEARLY", interval: 1, wantNext: "2025-02-28", wantOn: true},
		{name: "catch up one movement then future date", current: "2026-12-01", today: "2026-12-03", frequency: "DAILY", interval: 1, wantNext: "2026-12-04", wantOn: true},
		{name: "inclusive end date", current: "2026-12-01", today: "2026-12-01", frequency: "DAILY", interval: 1, end: "2026-12-02", wantNext: "2026-12-02", wantOn: true},
		{name: "past end date deactivates", current: "2026-12-01", today: "2026-12-01", frequency: "DAILY", interval: 1, end: "2026-12-01", wantNext: "2026-12-02"},
		{name: "bad interval", current: "2026-12-01", today: "2026-12-01", frequency: "DAILY", interval: 0, wantErr: true},
		{name: "unknown frequency", current: "2026-12-01", today: "2026-12-01", frequency: "MONTH", interval: 1, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			current := mustDate(t, test.current)
			today := mustDate(t, test.today)
			var end *time.Time
			if test.end != "" {
				value := mustDate(t, test.end)
				end = &value
			}
			got, err := Advance(current, today, test.frequency, test.interval, end)
			if (err != nil) != test.wantErr {
				t.Fatalf("Advance() error = %v, wantErr %v", err, test.wantErr)
			}
			if err != nil {
				return
			}
			if got.NextDate.Format("2006-01-02") != test.wantNext || got.Active != test.wantOn {
				t.Fatalf("Advance() = %s active=%v, want %s active=%v", got.NextDate.Format("2006-01-02"), got.Active, test.wantNext, test.wantOn)
			}
		})
	}
}

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
