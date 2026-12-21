package readapi

import (
	"encoding/json"
	"testing"
	"time"
)

func TestInstantTimeMarshalPreservesJacksonFractionPrecision(t *testing.T) {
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
			encoded, err := json.Marshal(instantTime(test.value))
			if err != nil {
				t.Fatalf("marshal instant: %v", err)
			}
			if string(encoded) != test.want {
				t.Fatalf("instant JSON = %s, want %s", encoded, test.want)
			}
		})
	}
}
