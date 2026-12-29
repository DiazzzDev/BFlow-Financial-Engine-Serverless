package dashboard

import (
	"strings"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestBudgetHealthQueryCarriesClippedPeriodWithoutManySQLParameters(t *testing.T) {
	query, args, err := budgetHealthQuery([]BudgetRow{{
		ID: "budget-1", StartDate: "2025-01-31", Period: "MONTHLY",
		Scope: "WALLET", Currency: "USD",
	}}, "user-1")
	if err != nil {
		t.Fatalf("budgetHealthQuery() error = %v", err)
	}
	if !strings.Contains(query, "jsonb_to_recordset($1::jsonb)") || len(args) != 1 {
		t.Fatalf("query args = %d, query = %s", len(args), query)
	}
	var periods []budgetHealthPeriod
	if err := json.Unmarshal([]byte(args[0].(string)), &periods); err != nil {
		t.Fatalf("decode period parameter: %v", err)
	}
	if len(periods) != 1 || periods[0].EndDate != "2025-02-28" || periods[0].UserID != "user-1" {
		t.Fatalf("period params = %#v", periods)
	}
}
