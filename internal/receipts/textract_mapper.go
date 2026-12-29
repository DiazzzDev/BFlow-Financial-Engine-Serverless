package receipts

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func mapFields(fields []ExpenseField) (Extraction, error) {
	byType := make(map[string]ExpenseField, len(fields))
	for _, field := range fields {
		current, exists := byType[field.Type]
		if !exists || confidence(field) > confidence(current) {
			byType[field.Type] = field
		}
	}
	vendor := cleanField(byType["VENDOR_NAME"])
	total := amountField(byType["TOTAL"])
	date := dateField(byType["INVOICE_RECEIPT_DATE"])
	confidenceScore := averageConfidence(byType["VENDOR_NAME"], byType["TOTAL"], byType["INVOICE_RECEIPT_DATE"])
	ordered := append([]ExpenseField(nil), fields...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Type < ordered[j].Type })
	payload, err := json.Marshal(ordered)
	if err != nil {
		return Extraction{}, fmt.Errorf("encode Textract summary fields: %w", err)
	}
	typeName := "EXPENSE"
	return Extraction{Type: typeName, Title: vendor, Amount: total, Date: date, Confidence: confidenceScore, RawPayloadJSON: string(payload)}, nil
}

func confidence(field ExpenseField) float64 {
	if field.Confidence == nil {
		return -1
	}
	return *field.Confidence
}

func cleanField(field ExpenseField) *string {
	if field.Value == nil {
		return nil
	}
	value := strings.TrimSpace(*field.Value)
	if value == "" {
		return nil
	}
	return &value
}

func amountField(field ExpenseField) *string {
	raw := cleanField(field)
	if raw == nil {
		return nil
	}
	var normalized strings.Builder
	for _, character := range *raw {
		if character >= '0' && character <= '9' || character == '.' || character == ',' || character == '-' {
			normalized.WriteRune(character)
		}
	}
	value := strings.ReplaceAll(normalized.String(), ",", "")
	rational, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil
	}
	value = rational.Abs(rational).FloatString(2)
	return &value
}

func dateField(field ExpenseField) *string {
	raw := cleanField(field)
	if raw == nil {
		return nil
	}
	for _, layout := range []string{time.DateOnly, "01/02/2006", "1/2/2006", "02/01/2006", "January 2, 2006"} {
		parsed, err := time.Parse(layout, *raw)
		if err == nil {
			value := parsed.Format(time.DateOnly)
			return &value
		}
	}
	return nil
}

func averageConfidence(fields ...ExpenseField) *float64 {
	var total float64
	count := 0
	for _, field := range fields {
		if field.Confidence == nil || math.IsNaN(*field.Confidence) {
			continue
		}
		total += *field.Confidence
		count++
	}
	if count == 0 {
		return nil
	}
	average := math.Round((total/float64(count))*100) / 100
	return &average
}
