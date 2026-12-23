package dashboard

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

const dashboardBalanceTotalSQL = "SELECT COALESCE(SUM(w.balance), 0)::text " +
	"FROM wallets w JOIN wallet_users wu ON wu.wallet_id = w.id " +
	"WHERE wu.user_id = $1::uuid AND ($2::uuid IS NULL OR w.id = $2::uuid)"

const dashboardIncomeTotalSQL = "SELECT COALESCE(SUM(e.amount), 0)::text " +
	"FROM incomes e WHERE e.date BETWEEN $2::date AND $3::date " +
	"AND e.wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid) " +
	"AND ($4::uuid IS NULL OR e.wallet_id = $4::uuid)"

const dashboardExpenseTotalSQL = "SELECT COALESCE(SUM(e.amount), 0)::text " +
	"FROM expenses e WHERE e.date BETWEEN $2::date AND $3::date " +
	"AND e.wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid) " +
	"AND ($4::uuid IS NULL OR e.wallet_id = $4::uuid)"

func (repository *postgresRepository) BalanceTotals(ctx context.Context, userID string, walletID *string, period MonthRange) (BalanceTotals, error) {
	var result BalanceTotals
	var walletFilter any
	if walletID != nil {
		walletFilter = *walletID
	}
	if err := repository.database.QueryRow(ctx, dashboardBalanceTotalSQL, userID, walletFilter).Scan(&result.Total); err != nil {
		return BalanceTotals{}, &repositoryError{operation: "sum dashboard balances", cause: err}
	}
	if err := repository.database.QueryRow(ctx, dashboardIncomeTotalSQL, userID, period.Start, period.End, walletFilter).Scan(&result.Income); err != nil {
		return BalanceTotals{}, &repositoryError{operation: "sum dashboard monthly income", cause: err}
	}
	if err := repository.database.QueryRow(ctx, dashboardExpenseTotalSQL, userID, period.Start, period.End, walletFilter).Scan(&result.Expenses); err != nil {
		return BalanceTotals{}, &repositoryError{operation: "sum dashboard monthly expenses", cause: err}
	}
	result.Total = zeroIfEmpty(result.Total)
	result.Income = zeroIfEmpty(result.Income)
	result.Expenses = zeroIfEmpty(result.Expenses)
	return result, nil
}

func zeroIfEmpty(value money.Decimal) money.Decimal {
	if value == "" {
		return money.Decimal("0")
	}
	return value
}
