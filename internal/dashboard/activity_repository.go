package dashboard

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
)

const dashboardRecentActivitySQL = "( " +
	"SELECT e.id::text, 'EXPENSE'::text, e.title, e.description, e.date::text, e.created_at, " +
	"(-e.amount)::text, w.currency::text, w.name, e.source::text, c.icon, c.color " +
	"FROM expenses e JOIN wallet_users wu ON wu.wallet_id = e.wallet_id " +
	"JOIN wallets w ON w.id = e.wallet_id LEFT JOIN categories c ON c.id = e.category_id " +
	"WHERE wu.user_id = $1::uuid AND $2::text IN ('ALL', 'EXPENSE') " +
	"AND (lower(e.title) LIKE $3 OR lower(COALESCE(e.description, '')) LIKE $3) " +
	") UNION ALL ( " +
	"SELECT i.id::text, 'INCOME'::text, i.title, i.description, i.date::text, i.created_at, " +
	"i.amount::text, w.currency::text, w.name, i.source::text, c.icon, c.color " +
	"FROM incomes i JOIN wallet_users wu ON wu.wallet_id = i.wallet_id " +
	"JOIN wallets w ON w.id = i.wallet_id LEFT JOIN categories c ON c.id = i.category_id " +
	"WHERE wu.user_id = $1::uuid AND $2::text IN ('ALL', 'INCOME') " +
	"AND (lower(i.title) LIKE $3 OR lower(COALESCE(i.description, '')) LIKE $3) " +
	") ORDER BY 5 DESC, 6 DESC, 2 ASC LIMIT $4"

func (repository *postgresRepository) RecentActivity(ctx context.Context, userID string, filter RecentFilter) ([]RecentActivity, error) {
	rows, err := repository.database.Query(ctx, dashboardRecentActivitySQL, userID, filter.Type, filter.Pattern, filter.Limit)
	if err != nil {
		return nil, &repositoryError{operation: "query dashboard recent activity", cause: err}
	}
	defer rows.Close()
	items := make([]RecentActivity, 0)
	for rows.Next() {
		var item RecentActivity
		var description, source, icon, color pgtype.Text
		if err := rows.Scan(&item.ID, &item.Type, &item.Name, &description, &item.Date,
			&item.CreatedAt, &item.Amount, &item.Currency, &item.WalletName,
			&source, &icon, &color); err != nil {
			return nil, &repositoryError{operation: "scan dashboard recent activity", cause: err}
		}
		item.Description = textPointer(description)
		item.Source = textPointer(source)
		item.CategoryIcon = textPointer(icon)
		item.CategoryColor = textPointer(color)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate dashboard recent activity", cause: err}
	}
	return items, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
