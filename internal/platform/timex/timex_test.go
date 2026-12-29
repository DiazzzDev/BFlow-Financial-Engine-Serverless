package timex

import (
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestInstantTimeMarshalPreservesFractionPrecision(t *testing.T) {
	tests := []struct {
		name  string
		value time.Time
		want  string
	}{
		{
			name:  "microseconds retain trailing zero",
			value: time.Date(2026, time.December, 17, 5, 6, 57, 736490000, time.UTC),
			want:  `"2026-12-17T05:06:57.736490Z"`,
		},
		{
			name:  "milliseconds use three digits",
			value: time.Date(2026, time.December, 17, 5, 6, 57, 736000000, time.UTC),
			want:  `"2026-12-17T05:06:57.736Z"`,
		},
		{
			name:  "whole seconds have no fraction",
			value: time.Date(2026, time.December, 17, 5, 6, 57, 0, time.UTC),
			want:  `"2026-12-17T05:06:57Z"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := json.Marshal(InstantTime(test.value))
			if err != nil {
				t.Fatalf("marshal instant: %v", err)
			}
			if string(encoded) != test.want {
				t.Fatalf("instant JSON = %s, want %s", encoded, test.want)
			}
		})
	}
}

func TestInstantTimeScanSupportsPostgresValuesAndReportsInvalidInputs(t *testing.T) {
	tests := []struct {
		name    string
		source  any
		want    time.Time
		wantErr bool
	}{
		{
			name:   "time value",
			source: time.Date(2026, time.December, 17, 5, 6, 57, 0, time.UTC),
			want:   time.Date(2026, time.December, 17, 5, 6, 57, 0, time.UTC),
		},
		{
			name:   "string",
			source: "2026-12-17T05:06:57.000001Z",
			want:   time.Date(2026, time.December, 17, 5, 6, 57, 1000, time.UTC),
		},
		{
			name:   "bytes",
			source: []byte("2026-12-17T05:06:57Z"),
			want:   time.Date(2026, time.December, 17, 5, 6, 57, 0, time.UTC),
		},
		{name: "nil is rejected", source: nil, wantErr: true},
		{name: "invalid instant", source: "not-an-instant", wantErr: true},
		{name: "unsupported value", source: int64(1), wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got InstantTime
			err := got.Scan(test.source)
			if (err != nil) != test.wantErr {
				t.Fatalf("Scan() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && !time.Time(got).Equal(test.want) {
				t.Fatalf("Scan() = %s, want %s", time.Time(got), test.want)
			}
		})
	}
}

func TestBusinessMonthRangesUseTheConfiguredLocalCalendar(t *testing.T) {
	location, err := LoadBusinessLocation()
	if err != nil {
		t.Fatalf("load business location: %v", err)
	}
	now := time.Date(2026, time.March, 1, 3, 0, 0, 0, time.UTC)

	start, today := BusinessMonthRange(now, location)
	if got, want := start.Format("2006-01-02 15:04 -0700"), "2026-02-01 00:00 -0600"; got != want {
		t.Fatalf("business month start = %q, want %q", got, want)
	}
	if got, want := today.Format("2006-01-02 15:04 -0700"), "2026-02-28 00:00 -0600"; got != want {
		t.Fatalf("business today = %q, want %q", got, want)
	}

	calendarStart, calendarEnd := CalendarMonthRange(time.Date(2024, time.February, 29, 12, 0, 0, 0, location), location)
	if calendarStart.Format("2006-01-02") != "2024-02-01" || calendarEnd.Format("2006-01-02") != "2024-02-29" {
		t.Fatalf("calendar month range = %s..%s", calendarStart.Format("2006-01-02"), calendarEnd.Format("2006-01-02"))
	}
}
