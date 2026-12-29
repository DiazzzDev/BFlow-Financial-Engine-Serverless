package transactions

import (
	"context"
	"testing"
)

func TestCSVImportAmountNormalizationAndHalfEvenRounding(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"1.234,56", "1234.56"},
		{"1,234.56", "1234.56"},
		{"12,345", "12345.00"},
		{"12.3450", "12.34"},
		{"12.3550", "12.36"},
		{"-12.3450", "12.34"},
	} {
		got, err := parseCSVAmount(test.input)
		if err != nil || got != test.want {
			t.Errorf("parseCSVAmount(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}
	if _, err := parseCSVAmount("1/2"); err == nil {
		t.Fatal("fraction syntax must be rejected like Java BigDecimal")
	}
}

func TestCSVImportHeaderDetectionAndWindows1252(t *testing.T) {
	headers := []string{"TÍTULO", "Monto", "Categoría", "Descripción", "Fecha", "Tipo"}
	mapping, err := mapCSVHeaders(headers)
	if err != nil {
		t.Fatalf("map Spanish CSV headers: %v", err)
	}
	if mapping[csvTitle] != 0 || mapping[csvAmount] != 1 || mapping[csvCategory] != 2 || mapping[csvDescription] != 3 || mapping[csvDate] != 4 || mapping[csvType] != 5 {
		t.Fatalf("unexpected CSV header mapping: %#v", mapping)
	}
	if got := decodeCSVText([]byte{'c', 'a', 'f', 0xE9}); got != "café" {
		t.Fatalf("Windows-1252 fallback decoded %q, want café", got)
	}
}

func TestCSVImportKeepsInvalidRowsAndResolvedTransactions(t *testing.T) {
	content := []byte("type,title,amount,category\nEXPENSE,Good lunch,12.34,Food\nTRANSFER,Good transfer,5.00,Food\n")
	results, pending, err := parseCSV(context.Background(), content, "en", csvTestCategoryLookup)
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	assertCSVSuccessfulRow(t, results, pending)
	assertCSVRejectedTransfer(t, results)
}

func csvTestCategoryLookup(_ context.Context, name string) (resolvedCSVCategory, bool, error) {
	return resolvedCSVCategory{id: "category-id", typeName: "EXPENSE"}, name == "Food", nil
}

func assertCSVSuccessfulRow(t *testing.T, results []*CSVImportResult, pending []parsedCSVRow) {
	t.Helper()
	if len(results) != 2 || len(pending) != 1 || results[0] != nil {
		t.Fatalf("parse results/pending = %#v/%#v", results, pending)
	}
	if results[1] == nil {
		t.Fatal("transfer row should be rejected")
	}
	if pending[0].title != "Good lunch" || pending[0].kind != "EXPENSE" || pending[0].amount != "12.34" {
		t.Fatalf("unexpected parsed transaction: %+v", pending[0])
	}
}

func assertCSVRejectedTransfer(t *testing.T, results []*CSVImportResult) {
	t.Helper()
	result := results[1]
	if result.Success {
		t.Fatalf("transfer row unexpectedly succeeded: %+v", result)
	}
	if result.Type == nil || *result.Type != "TRANSFER" {
		t.Fatalf("transfer row type = %v", result.Type)
	}
	if result.Message == nil || *result.Message != "Transfers are not supported via import" {
		t.Fatalf("transfer row message = %v", result.Message)
	}
}
