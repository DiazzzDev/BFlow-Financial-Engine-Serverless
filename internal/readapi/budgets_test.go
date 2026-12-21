package readapi

import (
	"errors"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

func TestCalculateBudgetUsesJavaHalfUpForNegativePercentage(t *testing.T) {
	row := budgetRow{
		ID: "budget-1", Amount: "1.00", Spent: "-0.01995",
		ThresholdWarning: 50, ThresholdCritical: 75,
	}

	got, err := calculateBudget(row)
	if err != nil {
		t.Fatalf("calculateBudget() error = %v", err)
	}
	if got.Percentage != -2 {
		t.Fatalf("calculateBudget() percentage = %d, want -2", got.Percentage)
	}
}

func TestCalculateBudgetReportsPercentageOverflow(t *testing.T) {
	row := budgetRow{
		ID: "budget-large", Amount: "1.00", Spent: "92233720368547758.08",
	}

	_, err := calculateBudget(row)
	if !errors.Is(err, money.ErrOutOfRange) {
		t.Fatalf("calculateBudget() error = %v, want money.ErrOutOfRange", err)
	}
}
