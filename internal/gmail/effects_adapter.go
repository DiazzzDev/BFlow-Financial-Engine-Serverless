package gmail

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

type effectExpenseAnalyzer struct{ adapter *effects.TextractAdapter }

// NewExpenseAnalyzer adapts the shared Textract client to Gmail's OCR ports.
func NewExpenseAnalyzer(adapter *effects.TextractAdapter) ExpenseAnalyzer {
	return effectExpenseAnalyzer{adapter: adapter}
}

func (analyzer effectExpenseAnalyzer) StartExpenseAnalysis(ctx context.Context, key, token string) (string, error) {
	return analyzer.adapter.StartExpenseAnalysis(ctx, key, token)
}

func (analyzer effectExpenseAnalyzer) GetExpenseAnalysis(ctx context.Context, jobID string) ([]ExpenseField, error) {
	fields, err := analyzer.adapter.GetExpenseAnalysis(ctx, jobID)
	if err != nil {
		return nil, err
	}
	result := make([]ExpenseField, 0, len(fields))
	for _, field := range fields {
		result = append(result, ExpenseField{Type: field.Type, Value: field.Value, Confidence: field.Confidence})
	}
	return result, nil
}
