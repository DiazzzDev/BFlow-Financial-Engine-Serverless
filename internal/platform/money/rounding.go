package money

import (
	"errors"
	"fmt"
	"math/big"
)

type RoundingMode uint8

const (
	HalfUp RoundingMode = iota + 1
	HalfEven
)

var (
	ErrDivisionByZero = errors.New("division by zero")
	ErrInvalidMode    = errors.New("invalid rounding mode")
	ErrInvalidScale   = errors.New("scale must be non-negative")
	ErrOutOfRange     = errors.New("rounded integer is out of range")
)

func Round(value *big.Rat, scale int, mode RoundingMode) (Decimal, error) {
	if value == nil {
		return "", fmt.Errorf("round decimal: value is nil")
	}
	if scale < 0 {
		return "", ErrInvalidScale
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(factor))
	integer, err := roundInteger(scaled, mode)
	if err != nil {
		return "", err
	}
	result := new(big.Rat).SetFrac(integer, factor)
	return Decimal(result.FloatString(scale)), nil
}

func Divide(value *big.Rat, divisor, scale int, mode RoundingMode) (Decimal, error) {
	if divisor == 0 {
		return "", ErrDivisionByZero
	}
	if value == nil {
		return "", fmt.Errorf("divide decimal: value is nil")
	}
	quotient := new(big.Rat).Quo(value, big.NewRat(int64(divisor), 1))
	return Round(quotient, scale, mode)
}

func RoundToInt(value *big.Rat, mode RoundingMode) (int, error) {
	if value == nil {
		return 0, fmt.Errorf("round integer: value is nil")
	}
	rounded, err := roundInteger(value, mode)
	if err != nil {
		return 0, err
	}
	if !rounded.IsInt64() {
		return 0, ErrOutOfRange
	}
	result := rounded.Int64()
	maxInt := int64(^uint(0) >> 1)
	minInt := -maxInt - 1
	if result < minInt || result > maxInt {
		return 0, ErrOutOfRange
	}
	return int(result), nil
}

func roundInteger(value *big.Rat, mode RoundingMode) (*big.Int, error) {
	if mode != HalfUp && mode != HalfEven {
		return nil, ErrInvalidMode
	}
	quotient := new(big.Int)
	remainder := new(big.Int)
	quotient.QuoRem(value.Num(), value.Denom(), remainder)
	comparison := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1).Cmp(value.Denom())
	if comparison > 0 || (comparison == 0 && (mode == HalfUp || quotient.Bit(0) != 0)) {
		if value.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	return quotient, nil
}
