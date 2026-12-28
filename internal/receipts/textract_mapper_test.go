package receipts

import "testing"

func TestMapFieldsSelectsHighestConfidenceAndNormalizesAmount(t *testing.T) {
	low, high, total := 60.0, 94.0, 89.5
	lowVendor, highVendor, amount := "wrong", " Market ", "-$1,234.50"
	fields := []ExpenseField{
		{Type: "VENDOR_NAME", Value: &lowVendor, Confidence: &low},
		{Type: "VENDOR_NAME", Value: &highVendor, Confidence: &high},
		{Type: "TOTAL", Value: &amount, Confidence: &total},
	}
	result, err := mapFields(fields)
	if err != nil {
		t.Fatal(err)
	}
	if result.Title == nil || *result.Title != "Market" || result.Amount == nil || *result.Amount != "1234.50" {
		t.Fatalf("unexpected mapping: %#v", result)
	}
}

func TestAmountFieldRejectsUnparseableValue(t *testing.T) {
	value := "USD --"
	if amountField(ExpenseField{Value: &value}) != nil {
		t.Fatal("invalid amount should not be returned as zero")
	}
}
