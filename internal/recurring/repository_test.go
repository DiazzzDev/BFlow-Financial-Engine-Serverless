package recurring

import (
	"strings"
	"testing"
)

func TestTruncateFailureReasonMatchesDatabaseLimit(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "preserves spaces", in: "  reason  ", want: "  reason  "},
		{name: "truncates by characters", in: strings.Repeat("ñ", 151), want: strings.Repeat("ñ", 150)},
		{name: "keeps empty reason", in: "", want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := truncate(test.in, 150); got != test.want {
				t.Fatalf("truncate() = %q, want %q", got, test.want)
			}
		})
	}
}
