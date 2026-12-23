package transactions

import (
	"reflect"
	"strings"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

func TestBuildQuerySQLForTransactionTypesAndSorts(t *testing.T) {
	types := []struct {
		name  string
		value *string
	}{
		{name: "all types"},
		{name: "expense", value: stringPointer("EXPENSE")},
		{name: "income", value: stringPointer("INCOME")},
		{name: "transfer", value: stringPointer("TRANSFER")},
	}
	sorts := []struct {
		name      string
		orders    []paging.SortOrder
		column    string
		direction string
	}{
		{name: "default", column: "txn_date", direction: "DESC"},
		{name: "date ascending", orders: []paging.SortOrder{{Property: "date", Ascending: true}}, column: "txn_date", direction: "ASC"},
		{name: "date descending", orders: []paging.SortOrder{{Property: "date"}}, column: "txn_date", direction: "DESC"},
		{name: "amount ascending", orders: []paging.SortOrder{{Property: "amount", Ascending: true}}, column: "amount", direction: "ASC"},
		{name: "amount descending", orders: []paging.SortOrder{{Property: "amount"}}, column: "amount", direction: "DESC"},
		{name: "unsupported sort falls back", orders: []paging.SortOrder{{Property: "title", Ascending: true}}, column: "txn_date", direction: "DESC"},
		{name: "only first sort is used", orders: []paging.SortOrder{{Property: "amount", Ascending: true}, {Property: "date"}}, column: "amount", direction: "ASC"},
	}
	for _, transactionType := range types {
		for _, sort := range sorts {
			t.Run(transactionType.name+" / "+sort.name, func(t *testing.T) {
				request := ListRequest{
					UserID: "user-id", Global: true,
					Page:    paging.Request{Number: 2, Size: 5, Sort: sort.orders},
					Filters: Filters{Type: transactionType.value},
				}
				got := buildQuery(request)
				branches := expectedBranches(transactionType.value)
				unified := strings.Join(branches, "\nUNION ALL\n")
				wantCount := transactionCommonCTE + " SELECT count(*) FROM (" + unified + ") unified_rows"
				wantPage := transactionCommonCTE + " SELECT * FROM (" + unified + ") unified_rows ORDER BY " +
					sort.column + " " + sort.direction + " LIMIT $17 OFFSET $18"
				if got.countSQL != wantCount {
					t.Fatalf("count SQL differs:\nwant: %s\n got: %s", wantCount, got.countSQL)
				}
				if got.pageSQL != wantPage {
					t.Fatalf("page SQL differs:\nwant: %s\n got: %s", wantPage, got.pageSQL)
				}
			})
		}
	}
}

func TestBuildQueryArgumentsCoverFiltersAndPage(t *testing.T) {
	queryPattern := "%COFFEE%"
	typeFilter := "EXPENSE"
	contributorIDs := "00000000-0000-4000-8000-000000000001"
	categoryIDs := "00000000-0000-4000-8000-000000000002"
	dateFrom := "2026-01-01"
	dateTo := "2026-01-31"
	dateFromInstant := "2026-01-01T00:00:00Z"
	dateToExclusive := "2026-02-01T00:00:00Z"
	filterWalletID := "00000000-0000-4000-8000-000000000003"
	minimumAmount := "-20.50"
	maximumAmount := "500"
	request := ListRequest{
		UserID: "user-id", Global: true, Page: paging.Request{Number: 3, Size: 10},
		Filters: Filters{
			QueryPattern: &queryPattern, Type: &typeFilter, ContributorIDs: &contributorIDs,
			HasContributors: true, CategoryIDs: &categoryIDs, HasCategories: true,
			DateFrom: &dateFrom, DateTo: &dateTo, DateFromInstant: &dateFromInstant,
			DateToExclusive: &dateToExclusive, FilterWalletID: &filterWalletID,
			MinimumAmount: &minimumAmount, MaximumAmount: &maximumAmount,
		},
	}
	got := buildQuery(request)
	want := []any{
		"user-id", (*string)(nil), &filterWalletID, &typeFilter, &queryPattern, true,
		&contributorIDs, true, &dateFrom, &dateTo, &dateFromInstant, &dateToExclusive,
		true, &categoryIDs, &minimumAmount, &maximumAmount,
	}
	wantPage := append(append([]any(nil), want...), 10, 30)
	if !reflect.DeepEqual(got.countArgs, want) {
		t.Fatalf("count args = %#v, want %#v", got.countArgs, want)
	}
	if !reflect.DeepEqual(got.pageArgs, wantPage) {
		t.Fatalf("page args = %#v, want %#v", got.pageArgs, wantPage)
	}
}

func TestBuildQueryUsesWalletScopeArgument(t *testing.T) {
	request := ListRequest{UserID: "user-id", WalletID: "wallet-id", Page: paging.Request{Number: 1, Size: 20}}
	got := buildQuery(request)
	wantWalletID := "wallet-id"
	if got.countArgs[1] == nil || !reflect.DeepEqual(got.countArgs[1], &wantWalletID) {
		t.Fatalf("wallet scope argument = %#v, want %q", got.countArgs[1], wantWalletID)
	}
	if got.pageArgs[16] != 20 || got.pageArgs[17] != 20 {
		t.Fatalf("page args = %#v, want size 20 and offset 20", got.pageArgs[16:])
	}
}

func expectedBranches(transactionType *string) []string {
	branches := []string{transactionExpenseBranch, transactionIncomeBranch, transactionTransferBranch}
	if transactionType == nil {
		return branches
	}
	switch *transactionType {
	case "EXPENSE":
		return branches[:1]
	case "INCOME":
		return branches[1:2]
	case "TRANSFER":
		return branches[2:]
	default:
		return branches
	}
}

func stringPointer(value string) *string {
	return &value
}
