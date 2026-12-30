package authz

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	// ErrUserNotFound is returned when a Cognito subject has no local account.
	ErrUserNotFound = httpx.ErrUserNotFound
	// ErrAccountNotActive is returned when the local account is not active.
	ErrAccountNotActive = httpx.ErrAccountNotActive
	// ErrWalletMembership is returned when the user is not a wallet member.
	ErrWalletMembership = errors.New("user does not belong to wallet")
	// ErrBudgetNotOwned is returned when the budget is not owned by the user.
	ErrBudgetNotOwned = errors.New("budget not found")
)

// ReadOperation identifies a protected read operation.
type ReadOperation string

// Read operations identify the permissions resolved for each API endpoint.
const (
	DashboardBalance       ReadOperation = "dashboard.balance"
	DashboardAverages      ReadOperation = "dashboard.averages"
	DashboardRecent        ReadOperation = "dashboard.recent-activity"
	DashboardBudgetsHealth ReadOperation = "dashboard.budgets-health"
	WalletList             ReadOperation = "wallets.list"
	WalletDetail           ReadOperation = "wallets.detail"
	WalletInfo             ReadOperation = "wallets.info"
	WalletExpenses         ReadOperation = "wallets.expenses"
	WalletIncomes          ReadOperation = "wallets.incomes"
	WalletMembers          ReadOperation = "wallets.members"
	TransactionsGlobal     ReadOperation = "transactions.global"
	TransactionsWallet     ReadOperation = "transactions.wallet"
	TransfersHistory       ReadOperation = "transfers.history"
	BudgetsList            ReadOperation = "budgets.list"
	BudgetDetail           ReadOperation = "budgets.detail"
	BudgetsWallet          ReadOperation = "budgets.wallet"
	BudgetStatus           ReadOperation = "budgets.status"
	BudgetWalletSummary    ReadOperation = "budgets.wallet-summary"
	CategoriesList         ReadOperation = "categories.list"
	NotificationsList      ReadOperation = "notifications.list"
	NotificationsUnread    ReadOperation = "notifications.unread-count"
)

// RequiresActiveAccount reports whether the read requires an active account.
func RequiresActiveAccount(operation ReadOperation) bool {
	switch operation {
	case DashboardBalance, DashboardAverages, DashboardRecent,
		DashboardBudgetsHealth, WalletList, WalletDetail, WalletInfo,
		WalletExpenses, WalletIncomes, WalletMembers, TransactionsGlobal,
		TransactionsWallet, TransfersHistory, BudgetsList, BudgetDetail, BudgetsWallet,
		BudgetStatus, BudgetWalletSummary:
		return true
	default:
		return false
	}
}

// ResolveUserID maps a Cognito subject to a local user after account checks.
func ResolveUserID(ctx context.Context, db pg.QueryRower, subject string, operation ReadOperation) (string, error) {
	if subject == "" {
		return "", fmt.Errorf("cognito subject is required")
	}

	var userID, status string
	err := db.QueryRow(ctx, `
		SELECT id::text, status
		FROM users
		WHERE cognito_sub = $1
	`, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve Cognito subject: %w", err)
	}
	if RequiresActiveAccount(operation) && status != "ACTIVE" {
		return "", ErrAccountNotActive
	}
	return userID, nil
}

// WalletIDs returns the wallet identifiers visible to a user.
func WalletIDs(ctx context.Context, db pg.Queryer, userID string) ([]pgtype.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT wallet_id
		FROM wallet_users
		WHERE user_id = $1::uuid
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query authorized wallet ids: %w", err)
	}
	defer rows.Close()

	var walletIDs []pgtype.UUID
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan authorized wallet id: %w", err)
		}
		walletIDs = append(walletIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate authorized wallet ids: %w", err)
	}
	return walletIDs, nil
}

// RequireWalletMember checks that a user belongs to the requested wallet.
func RequireWalletMember(ctx context.Context, db pg.QueryRower, userID, walletID string) error {
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM wallet_users
			WHERE wallet_id = $1::uuid
			  AND user_id = $2::uuid
		)
	`, walletID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check wallet membership: %w", err)
	}
	if !exists {
		return ErrWalletMembership
	}
	return nil
}

// RequireBudgetOwner checks that a user owns the requested budget.
func RequireBudgetOwner(ctx context.Context, db pg.QueryRower, userID, budgetID string) error {
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM budgets
			WHERE id = $1::uuid
			  AND user_id = $2::uuid
		)
	`, budgetID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check budget ownership: %w", err)
	}
	if !exists {
		return ErrBudgetNotOwned
	}
	return nil
}
