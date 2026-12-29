package money

import (
	"errors"
	"math/big"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestRoundTieModesAndSigns(t *testing.T) {
	tests := []struct {
		name  string
		value string
		mode  RoundingMode
		want  string
	}{
		{name: "positive half up", value: "2.5", mode: HalfUp, want: "3"},
		{name: "negative half up away from zero", value: "-2.5", mode: HalfUp, want: "-3"},
		{name: "positive even tie", value: "2.5", mode: HalfEven, want: "2"},
		{name: "positive odd tie", value: "3.5", mode: HalfEven, want: "4"},
		{name: "negative even tie", value: "-2.5", mode: HalfEven, want: "-2"},
		{name: "negative odd tie", value: "-3.5", mode: HalfEven, want: "-4"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, ok := new(big.Rat).SetString(test.value)
			if !ok {
				t.Fatal("invalid test rational")
			}
			got, err := Round(value, 0, test.mode)
			if err != nil {
				t.Fatalf("Round() error = %v", err)
			}
			if string(got) != test.want {
				t.Fatalf("Round() = %s, want %s", got, test.want)
			}
		})
	}
}

func TestRoundScalesAndLargeValues(t *testing.T) {
	tests := []struct {
		value string
		scale int
		want  string
	}{
		{value: "12345.6789", scale: 0, want: "12346"},
		{value: "12345.6789", scale: 2, want: "12345.68"},
		{value: "12345.6789", scale: 4, want: "12345.6789"},
		{value: "999999999999999999999.5555", scale: 2, want: "999999999999999999999.56"},
	}
	for _, test := range tests {
		value, ok := new(big.Rat).SetString(test.value)
		if !ok {
			t.Fatalf("invalid test rational %q", test.value)
		}
		got, err := Round(value, test.scale, HalfUp)
		if err != nil {
			t.Fatalf("Round(%q) error = %v", test.value, err)
		}
		if string(got) != test.want {
			t.Errorf("Round(%q, %d) = %s, want %s", test.value, test.scale, got, test.want)
		}
	}
}

func TestDivideRejectsZeroAndSupportsFractionalTies(t *testing.T) {
	value := big.NewRat(1, 1)
	if _, err := Divide(value, 0, 2, HalfUp); !errors.Is(err, ErrDivisionByZero) {
		t.Fatalf("Divide() error = %v, want ErrDivisionByZero", err)
	}
	got, err := Divide(value, 8, 2, HalfUp)
	if err != nil {
		t.Fatalf("Divide() error = %v", err)
	}
	if got != "0.13" {
		t.Fatalf("Divide() = %s, want 0.13", got)
	}
}

func TestRoundToIntChecksRange(t *testing.T) {
	tests := []struct {
		value string
		want  int
		err   error
	}{
		{value: "12.5", want: 13},
		{value: "-12.5", want: -13},
		{value: "9223372036854775808", err: ErrOutOfRange},
		{value: "-9223372036854775809", err: ErrOutOfRange},
	}
	for _, test := range tests {
		value, ok := new(big.Rat).SetString(test.value)
		if !ok {
			t.Fatalf("invalid test rational %q", test.value)
		}
		got, err := RoundToInt(value, HalfUp)
		if !errors.Is(err, test.err) || (err == nil && got != test.want) {
			t.Errorf("RoundToInt(%q) = %d, %v; want %d, %v", test.value, got, err, test.want, test.err)
		}
	}
}

func TestRoundRejectsInvalidConfiguration(t *testing.T) {
	value := big.NewRat(1, 1)
	if _, err := Round(value, -1, HalfUp); !errors.Is(err, ErrInvalidScale) {
		t.Fatalf("Round() scale error = %v", err)
	}
	if _, err := Round(value, 2, RoundingMode(255)); !errors.Is(err, ErrInvalidMode) {
		t.Fatalf("Round() mode error = %v", err)
	}
}

func TestPercentageAndDecimalJSON(t *testing.T) {
	percentage, err := Percentage(big.NewRat(1, 8), big.NewRat(1, 1), 2, HalfEven)
	if err != nil {
		t.Fatalf("Percentage() error = %v", err)
	}
	if percentage != "12.50" {
		t.Fatalf("Percentage() = %s, want 12.50", percentage)
	}
	if _, err := Percentage(big.NewRat(1, 1), new(big.Rat), 2, HalfUp); !errors.Is(err, ErrDivisionByZero) {
		t.Fatalf("Percentage() zero total error = %v", err)
	}

	encoded, err := json.Marshal(Decimal("999999999999999999999.23"))
	if err != nil {
		t.Fatalf("marshal Decimal: %v", err)
	}
	if string(encoded) != "999999999999999999999.23" {
		t.Fatalf("Decimal JSON = %s", encoded)
	}
}
