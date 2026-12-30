package budgets

import (
	"net/url"
	"testing"
)

//nolint:gocognit,gocyclo // Keep one table-driven filter contract and its edge assertions together.
func TestParseFilter(t *testing.T) {
	tests := []struct {
		name       string
		values     url.Values
		wantQuery  string
		wantWallet string
		wantStatus string
		wantErr    string
	}{
		{name: "empty filter", values: url.Values{}, wantQuery: ""},
		{name: "trim and uppercase enum", values: url.Values{"query": {"  Food "}, "scope": {"wallet_category"}, "period": {"monthly"}, "status": {"warning"}}, wantQuery: "Food", wantStatus: "WARNING"},
		{name: "uuid filter", values: url.Values{"walletId": {"00000000-0000-4000-8000-000000000201"}}, wantWallet: "00000000-0000-4000-8000-000000000201"},
		{name: "invalid uuid", values: url.Values{"walletId": {"bad"}}, wantErr: "walletId must be a UUID"},
		{name: "invalid status", values: url.Values{"status": {"paused"}}, wantErr: "invalid enum value"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseFilter(test.values)
			if test.wantErr != "" {
				if err == nil || err.Error() != test.wantErr {
					t.Fatalf("parseFilter() error = %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseFilter() error = %v", err)
			}
			if got.Query != test.wantQuery || got.Status == nil && test.wantStatus != "" ||
				got.WalletID == nil && test.wantWallet != "" {
				t.Fatalf("parseFilter() = %+v", got)
			}
			if got.Status != nil && *got.Status != test.wantStatus {
				t.Fatalf("status = %q, want %q", *got.Status, test.wantStatus)
			}
			if got.WalletID != nil && *got.WalletID != test.wantWallet {
				t.Fatalf("wallet id = %q, want %q", *got.WalletID, test.wantWallet)
			}
		})
	}
}
