package authz

import "testing"

func TestRequiresActiveAccountMatchesMonolithReadServices(t *testing.T) {
	tests := []struct {
		operation ReadOperation
		want      bool
	}{
		{DashboardBalance, true},
		{WalletMembers, true},
		{TransactionsWallet, true},
		{BudgetDetail, true},
		{CategoriesList, false},
		{NotificationsList, false},
		{NotificationsUnread, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.operation), func(t *testing.T) {
			if got := RequiresActiveAccount(tt.operation); got != tt.want {
				t.Fatalf("RequiresActiveAccount(%q) = %v, want %v", tt.operation, got, tt.want)
			}
		})
	}
}
