package budgets

import (
	"context"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/jackc/pgx/v5"
)

func (repository *postgresRepository) Activity(ctx context.Context, userID string, row Row, start, end time.Time) (Activity, error) {
	activity := Activity{DailyAmounts: make(map[string]money.Decimal), Recent: make([]RecentActivityItem, 0)}
	args := []any{start.Format("2006-01-02"), end.Format("2006-01-02"), row.Scope, row.WalletID, row.CategoryID, userID}
	if err := repository.fetchDailyActivity(ctx, args, &activity); err != nil {
		return Activity{}, err
	}
	if err := repository.fetchRecentActivity(ctx, args, &activity); err != nil {
		return Activity{}, err
	}
	return activity, nil
}

func (repository *postgresRepository) fetchDailyActivity(ctx context.Context, args []any, activity *Activity) error {
	rows, err := repository.database.Query(ctx, budgetActivitySQL, args...)
	if err != nil {
		return &repositoryError{operation: "query budget period totals", cause: err}
	}
	defer rows.Close()
	for rows.Next() {
		var date string
		var amount money.Decimal
		var count int
		if err := rows.Scan(&date, &amount, &count); err != nil {
			return &repositoryError{operation: "scan budget period total", cause: err}
		}
		activity.DailyAmounts[date] = amount
		activity.TransactionCount += count
	}
	if err := rows.Err(); err != nil {
		return &repositoryError{operation: "iterate budget period totals", cause: err}
	}
	return nil
}

func (repository *postgresRepository) fetchRecentActivity(ctx context.Context, args []any, activity *Activity) error {
	rows, err := repository.database.Query(ctx, budgetRecentActivitySQL, args...)
	if err != nil {
		return &repositoryError{operation: "query recent budget activity", cause: err}
	}
	defer rows.Close()
	items, err := mapRecentRows(rows)
	if err != nil {
		return err
	}
	activity.Recent = append(activity.Recent, items...)
	return nil
}

func mapRecentRows(rows pgx.Rows) ([]RecentActivityItem, error) {
	items := make([]RecentActivityItem, 0)
	for rows.Next() {
		var item RecentActivityItem
		if err := rows.Scan(&item.ID, &item.Description, &item.Date, &item.Amount); err != nil {
			return nil, &repositoryError{operation: "scan recent budget activity", cause: err}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate recent budget activity", cause: err}
	}
	return items, nil
}

const budgetActivitySQL = `
	SELECT e.date::text, sum(e.amount)::text, count(*)::int
	FROM expenses e
	WHERE e.date BETWEEN $1::date AND $2::date
	  AND (
	      ($3 = 'WALLET' AND e.wallet_id = $4::uuid)
	      OR ($3 = 'WALLET_CATEGORY'
	          AND e.wallet_id = $4::uuid
	          AND e.category_id = $5::uuid)
	      OR ($3 = 'CATEGORY_GLOBAL'
	          AND e.category_id = $5::uuid
	          AND e.wallet_id IN (
	              SELECT wallet_id FROM wallet_users WHERE user_id = $6::uuid
	          ))
	  )
	GROUP BY e.date
	ORDER BY e.date ASC
`

const budgetRecentActivitySQL = `
	SELECT e.id::text, e.title, e.date::text, e.amount::text
	FROM expenses e
	WHERE e.date BETWEEN $1::date AND $2::date
	  AND (
	      ($3 = 'WALLET' AND e.wallet_id = $4::uuid)
	      OR ($3 = 'WALLET_CATEGORY'
	          AND e.wallet_id = $4::uuid
	          AND e.category_id = $5::uuid)
	      OR ($3 = 'CATEGORY_GLOBAL'
	          AND e.category_id = $5::uuid
	          AND e.wallet_id IN (
	              SELECT wallet_id FROM wallet_users WHERE user_id = $6::uuid
	          ))
	  )
	ORDER BY e.date DESC, e.created_at DESC
	LIMIT 5
`
