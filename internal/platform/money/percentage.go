package money

import (
	"fmt"
	"math/big"
)

// Percentage computes part/total as a decimal percentage at the requested scale.
func Percentage(part, total *big.Rat, scale int, mode RoundingMode) (Decimal, error) {
	if part == nil || total == nil {
		return "", fmt.Errorf("calculate percentage: values must not be nil")
	}
	if total.Sign() == 0 {
		return "", ErrDivisionByZero
	}
	value := new(big.Rat).Mul(part, big.NewRat(100, 1))
	value.Quo(value, total)
	return Round(value, scale, mode)
}
