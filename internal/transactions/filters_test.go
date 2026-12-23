package transactions

import (
	"net/url"
	"testing"
)

func TestParseFiltersNormalizesGlobalFilters(t *testing.T) {
	values := url.Values{
		"query":                  {"  groceries  "},
		"type":                   {"expense"},
		"contributorIds":         {"00000000-0000-4000-8000-000000000001, 00000000-0000-4000-8000-000000000002"},
		"categoryIds":            {"00000000-0000-4000-8000-000000000003"},
		"dateFrom":               {"2026-02-01"},
		"dateTo":                 {"2026-02-28"},
		"dateFromInstant":        {"2026-02-01T03:04:05+02:00"},
		"dateToExclusiveInstant": {"2026-03-01T00:00:00Z"},
		"filterWalletId":         {"00000000-0000-4000-8000-000000000004"},
		"minimumAmount":          {"-1.25"},
		"maximumAmount":          {"250.00"},
	}
	got, err := parseFilters(values, true)
	if err != nil {
		t.Fatalf("parseFilters() error = %v", err)
	}
	assertFilterString(t, got.QueryPattern, "%GROCERIES%")
	assertFilterString(t, got.Type, "EXPENSE")
	assertFilterString(t, got.ContributorIDs, "00000000-0000-4000-8000-000000000001,00000000-0000-4000-8000-000000000002")
	assertFilterString(t, got.CategoryIDs, "00000000-0000-4000-8000-000000000003")
	assertFilterString(t, got.DateFrom, "2026-02-01")
	assertFilterString(t, got.DateTo, "2026-02-28")
	assertFilterString(t, got.DateFromInstant, "2026-02-01T01:04:05Z")
	assertFilterString(t, got.DateToExclusive, "2026-03-01T00:00:00Z")
	assertFilterString(t, got.FilterWalletID, "00000000-0000-4000-8000-000000000004")
	assertFilterString(t, got.MinimumAmount, "-1.25")
	assertFilterString(t, got.MaximumAmount, "250.00")
	if !got.HasContributors || !got.HasCategories {
		t.Fatalf("list filter flags = contributors:%t categories:%t, want both true", got.HasContributors, got.HasCategories)
	}
}

func TestParseFiltersWalletScopeIgnoresGlobalOnlyFilters(t *testing.T) {
	values := url.Values{
		"dateFrom":               {"not-a-date"},
		"dateTo":                 {"not-a-date"},
		"dateFromInstant":        {"not-an-instant"},
		"dateToExclusiveInstant": {"not-an-instant"},
		"filterWalletId":         {"not-a-uuid"},
		"minimumAmount":          {"10"},
	}
	got, err := parseFilters(values, false)
	if err != nil {
		t.Fatalf("parseFilters() error = %v", err)
	}
	if got.DateFrom != nil || got.DateTo != nil || got.DateFromInstant != nil || got.DateToExclusive != nil || got.FilterWalletID != nil {
		t.Fatalf("wallet-scoped global-only filters were set: %+v", got)
	}
	assertFilterString(t, got.MinimumAmount, "10")
}

func TestParseFiltersRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
		global bool
		want   string
	}{
		{name: "type", values: url.Values{"type": {"refund"}}, want: "invalid transaction type"},
		{name: "contributor uuid", values: url.Values{"contributorIds": {"bad"}}, want: "query list contains an invalid UUID"},
		{name: "category uuid", values: url.Values{"categoryIds": {"bad"}}, want: "query list contains an invalid UUID"},
		{name: "date", values: url.Values{"dateFrom": {"2026/02/01"}}, global: true, want: "date must use YYYY-MM-DD"},
		{name: "instant", values: url.Values{"dateFromInstant": {"tomorrow"}}, global: true, want: "instant must be RFC3339"},
		{name: "wallet uuid", values: url.Values{"filterWalletId": {"bad"}}, global: true, want: "filterWalletId must be a UUID"},
		{name: "amount", values: url.Values{"maximumAmount": {"many"}}, want: "amount must be numeric"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseFilters(test.values, test.global)
			if err == nil || err.Error() != test.want {
				t.Fatalf("parseFilters() error = %v, want %q", err, test.want)
			}
		})
	}
}

func assertFilterString(t *testing.T, actual *string, want string) {
	t.Helper()
	if actual == nil || *actual != want {
		t.Fatalf("filter string = %v, want %q", actual, want)
	}
}
