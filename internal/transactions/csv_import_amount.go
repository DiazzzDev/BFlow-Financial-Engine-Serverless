package transactions

import (
	"fmt"
	"math/big"
	"strings"
)

func parseCSVAmount(value string) (string, error) {
	text, err := normalizeCSVAmountText(value)
	if err != nil {
		return "", err
	}
	amount, ok := new(big.Rat).SetString(text)
	if !ok {
		return "", fmt.Errorf("Invalid amount '%s'", value) //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	if amount.Sign() == 0 {
		return "", fmt.Errorf("amount must not be zero")
	}
	amount.Abs(amount)
	return roundCSVAmount(amount), nil
}

func normalizeCSVAmountText(value string) (string, error) {
	text := strings.ReplaceAll(strings.TrimSpace(value), " ", "")
	if text == "" {
		return "", fmt.Errorf("Missing 'amount' column") //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	if strings.Contains(text, "/") {
		return "", fmt.Errorf("Invalid amount '%s'", value) //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	comma, dot := strings.LastIndex(text, ","), strings.LastIndex(text, ".")
	if comma >= 0 && dot >= 0 {
		return normalizeMixedAmountSeparators(text, comma, dot), nil
	}
	if comma >= 0 || dot >= 0 {
		return normalizeSingleAmountSeparator(text, dot), nil
	}
	return text, nil
}

func normalizeMixedAmountSeparators(text string, comma, dot int) string {
	if comma > dot {
		return strings.ReplaceAll(strings.ReplaceAll(text, ".", ""), ",", ".")
	}
	return strings.ReplaceAll(text, ",", "")
}

func normalizeSingleAmountSeparator(text string, dot int) string {
	separator := ','
	if dot >= 0 {
		separator = '.'
	}
	separatorText := string(separator)
	count := strings.Count(text, separatorText)
	last := strings.LastIndex(text, separatorText)
	if len(text)-last-1 == 3 {
		return strings.ReplaceAll(text, separatorText, "")
	}
	if count > 1 {
		return strings.ReplaceAll(text[:last], separatorText, "") + "." + text[last+1:]
	}
	if separator == ',' {
		return strings.ReplaceAll(text, ",", ".")
	}
	return text
}

func roundCSVAmount(amount *big.Rat) string {
	scaled := new(big.Rat).Mul(amount, big.NewRat(100, 1))
	quotient, remainder := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	comparison := new(big.Int).Lsh(remainder, 1).Cmp(scaled.Denom())
	if comparison > 0 || comparison == 0 && quotient.Bit(0) == 1 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(quotient, big.NewInt(100)).FloatString(2)
}
