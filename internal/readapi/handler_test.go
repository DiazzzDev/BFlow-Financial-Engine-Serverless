package readapi

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRequestLanguageUsesPreferredSupportedLocale(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "English first", header: "en-US,en;q=0.9,es;q=0.8", want: "en"},
		{name: "Spanish first", header: "es,en;q=0.9", want: "es"},
		{name: "quality order", header: "es;q=0.2,en-US;q=0.9", want: "en"},
		{name: "unsupported locale", header: "fr-FR,fr;q=0.9", want: "es"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := requestLanguage(map[string]string{"Accept-Language": test.header}); got != test.want {
				t.Fatalf("requestLanguage(%q) = %q, want %q", test.header, got, test.want)
			}
		})
	}
}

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
