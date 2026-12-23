package readapi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const dashboardBudgetRowsSQL = `
	SELECT b.id::text, b.wallet_id::text, w.name,
	       b.category_id::text, c.name, b.scope::text, b.period::text,
	       b.start_date::text, b.amount::text, b.currency::text,
	       b.threshold_warning, b.threshold_critical, b.created_at,
	       b.updated_at, b.last_alert_status::text, NULL::text AS spent
	FROM budgets b
	LEFT JOIN wallets w ON w.id = b.wallet_id
	LEFT JOIN categories c ON c.id = b.category_id
	WHERE b.user_id = $1::uuid
`

const dashboardBudgetSpentSQL = `
WITH budget_periods (budget_id, start_date, end_date, scope, wallet_id,
                     category_id, user_id, currency) AS (VALUES %s)
SELECT p.budget_id::text, COALESCE(SUM(e.amount), 0)::text
FROM budget_periods p
LEFT JOIN expenses e
  ON e.date BETWEEN p.start_date AND p.end_date
 AND (
      (p.scope = 'WALLET' AND e.wallet_id = p.wallet_id)
      OR (p.scope = 'WALLET_CATEGORY'
          AND e.wallet_id = p.wallet_id AND e.category_id = p.category_id)
      OR (p.scope = 'CATEGORY_GLOBAL' AND e.category_id = p.category_id
          AND EXISTS (
              SELECT 1 FROM wallet_users wu
              JOIN wallets budget_wallet ON budget_wallet.id = wu.wallet_id
              WHERE wu.user_id = p.user_id
                AND budget_wallet.currency::text = p.currency
                AND wu.wallet_id = e.wallet_id
          ))
     )
GROUP BY p.budget_id
`

func (h *Handler) dashboardBudgetRows(ctx context.Context, userID string) ([]budgetRow, error) {
	rows, err := h.db.Query(ctx, dashboardBudgetRowsSQL, userID)
	if err != nil {
		return nil, fmt.Errorf("query dashboard budgets: %w", err)
	}
	items, err := mapDashboardBudgetRows(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	query, args, err := dashboardBudgetQuery(items, userID)
	if err != nil {
		return nil, err
	}
	spentRows, err := h.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query dashboard budget spending: %w", err)
	}
	spentByID, err := mapDashboardBudgetSpent(spentRows)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Spent = spentByID[items[index].ID]
	}
	return items, nil
}

func dashboardBudgetQuery(items []budgetRow, userID string) (string, []any, error) {
	rows := make([]string, 0, len(items))
	args := make([]any, 0, len(items)*8)
	for index, item := range items {
		start, err := time.Parse("2006-01-02", item.StartDate)
		if err != nil {
			return "", nil, fmt.Errorf("parse dashboard budget start date: %w", err)
		}
		end, err := dashboardBudgetPeriodEnd(start, item.Period)
		if err != nil {
			return "", nil, err
		}
		base := index*8 + 1
		rows = append(rows, fmt.Sprintf("($%d::uuid,$%d::date,$%d::date,$%d::text,$%d::uuid,$%d::uuid,$%d::uuid,$%d::text)",
			base, base+1, base+2, base+3, base+4, base+5, base+6, base+7))
		args = append(args, item.ID, item.StartDate, end.Format("2006-01-02"), item.Scope,
			item.WalletID, item.CategoryID, userID, item.Currency)
	}
	return fmt.Sprintf(dashboardBudgetSpentSQL, strings.Join(rows, ",")), args, nil
}

func mapDashboardBudgetRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]budgetRow, error) {
	defer rows.Close()
	items := make([]budgetRow, 0)
	for rows.Next() {
		row, err := scanBudgetRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan dashboard budget: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dashboard budgets: %w", err)
	}
	return items, nil
}

func mapDashboardBudgetSpent(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) (map[string]decimalNumber, error) {
	defer rows.Close()
	spent := make(map[string]decimalNumber)
	for rows.Next() {
		var id string
		var amount decimalNumber
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, fmt.Errorf("scan dashboard budget spending: %w", err)
		}
		spent[id] = amount
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dashboard budget spending: %w", err)
	}
	return spent, nil
}

func scanBudgetRow(row interface{ Scan(...any) error }) (budgetRow, error) {
	var item budgetRow
	var walletID, walletName, categoryID, categoryName pgtype.Text
	err := row.Scan(
		&item.ID, &walletID, &walletName, &categoryID, &categoryName,
		&item.Scope, &item.Period, &item.StartDate, &item.Amount,
		&item.Currency, &item.ThresholdWarning, &item.ThresholdCritical,
		&item.CreatedAt, &item.UpdatedAt, &item.LastAlertStatus, &item.Spent,
	)
	if err != nil {
		return budgetRow{}, err
	}
	item.WalletID = textPointer(walletID)
	item.WalletName = textPointer(walletName)
	item.CategoryID = textPointer(categoryID)
	item.CategoryName = textPointer(categoryName)
	return item, nil
}
