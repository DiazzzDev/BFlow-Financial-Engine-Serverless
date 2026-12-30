package wallets

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const countWalletExpensesSQL = `
	SELECT count(*) FROM expenses e
	WHERE e.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

const listWalletExpensesSQL = `
	SELECT e.id::text, e.title, e.description, e.amount::text,
	       e.date::text, e.recurring, e.wallet_id::text, w.name,
	       u.id::text, u.email, e.created_at
	FROM expenses e
	JOIN wallets w ON w.id = e.wallet_id
	JOIN users u ON u.id = e.user_id
	WHERE e.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

const countWalletIncomesSQL = `
	SELECT count(*) FROM incomes i
	WHERE i.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

const listWalletIncomesSQL = `
	SELECT i.id::text, i.title, i.description, i.amount::text,
	       i.date::text, i.wallet_id::text, w.name,
	       u.id::text, u.email, i.created_at, i.recurring
	FROM incomes i
	JOIN wallets w ON w.id = i.wallet_id
	JOIN users u ON u.id = i.user_id
	WHERE i.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

type postgresActivityRepository struct {
	database pg.Queryer
}

// NewActivityRepository constructs a new ActivityRepository.
func NewActivityRepository(database pg.Queryer) ActivityRepository {
	return &postgresActivityRepository{database: database}
}

func (repository *postgresActivityRepository) WalletExpenses(ctx context.Context, userID, walletID string, page paging.Request) (Page[Expense], error) {
	total, err := countWalletActivity(ctx, repository.database, walletActivityCount{
		query: countWalletExpensesSQL, walletID: walletID, userID: userID, operation: "count wallet expenses",
	})
	if err != nil {
		return Page[Expense]{}, err
	}
	order, err := paging.SQLOrder(page.Sort, activitySortColumns("e"))
	if err != nil {
		return Page[Expense]{}, &invalidSortError{cause: err}
	}
	items, err := repository.fetchExpenses(ctx, userID, walletID, page, order)
	if err != nil {
		return Page[Expense]{}, err
	}
	return Page[Expense]{Items: items, Total: total}, nil
}

func (repository *postgresActivityRepository) fetchExpenses(ctx context.Context, userID, walletID string, page paging.Request, order string) ([]Expense, error) {
	rows, err := repository.database.Query(ctx, fmt.Sprintf(listWalletExpensesSQL+"%s LIMIT $3 OFFSET $4", order), walletID, userID, page.Size, page.Number*page.Size)
	if err != nil {
		return nil, &repositoryError{operation: "query wallet expenses", cause: err}
	}
	defer rows.Close()
	return scanExpenses(rows)
}

func scanExpenses(rows pgx.Rows) ([]Expense, error) {
	items := make([]Expense, 0)
	for rows.Next() {
		var item Expense
		var description pgtype.Text
		var recurring pgtype.Bool
		if err := rows.Scan(&item.ID, &item.Title, &description, &item.Amount,
			&item.Date, &recurring, &item.WalletID, &item.WalletName,
			&item.ContributorID, &item.ContributorName, &item.CreatedAt); err != nil {
			return nil, &repositoryError{operation: "scan wallet expense", cause: err}
		}
		if description.Valid {
			item.Description = &description.String
		}
		if recurring.Valid {
			item.Recurring = &recurring.Bool
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate wallet expenses", cause: err}
	}
	return items, nil
}

func (repository *postgresActivityRepository) WalletIncomes(ctx context.Context, userID, walletID string, page paging.Request) (Page[Income], error) {
	total, err := countWalletActivity(ctx, repository.database, walletActivityCount{
		query: countWalletIncomesSQL, walletID: walletID, userID: userID, operation: "count wallet incomes",
	})
	if err != nil {
		return Page[Income]{}, err
	}
	order, err := paging.SQLOrder(page.Sort, activitySortColumns("i"))
	if err != nil {
		return Page[Income]{}, &invalidSortError{cause: err}
	}
	items, err := repository.fetchIncomes(ctx, userID, walletID, page, order)
	if err != nil {
		return Page[Income]{}, err
	}
	return Page[Income]{Items: items, Total: total}, nil
}

func (repository *postgresActivityRepository) fetchIncomes(ctx context.Context, userID, walletID string, page paging.Request, order string) ([]Income, error) {
	rows, err := repository.database.Query(ctx, fmt.Sprintf(listWalletIncomesSQL+"%s LIMIT $3 OFFSET $4", order), walletID, userID, page.Size, page.Number*page.Size)
	if err != nil {
		return nil, &repositoryError{operation: "query wallet incomes", cause: err}
	}
	defer rows.Close()
	return scanIncomes(rows)
}

func scanIncomes(rows pgx.Rows) ([]Income, error) {
	items := make([]Income, 0)
	for rows.Next() {
		var item Income
		var description pgtype.Text
		var recurring pgtype.Bool
		if err := rows.Scan(&item.ID, &item.Title, &description, &item.Amount,
			&item.Date, &item.WalletID, &item.WalletName,
			&item.ContributorID, &item.ContributorName, &item.CreatedAt, &recurring); err != nil {
			return nil, &repositoryError{operation: "scan wallet income", cause: err}
		}
		if description.Valid {
			item.Description = &description.String
		}
		if recurring.Valid {
			item.Recurring = &recurring.Bool
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate wallet incomes", cause: err}
	}
	return items, nil
}

type walletActivityCount struct {
	query     string
	walletID  string
	userID    string
	operation string
}

func countWalletActivity(ctx context.Context, database pg.Queryer, count walletActivityCount) (int64, error) {
	var total int64
	if err := database.QueryRow(ctx, count.query, count.walletID, count.userID).Scan(&total); err != nil {
		return 0, &repositoryError{operation: count.operation, cause: err}
	}
	return total, nil
}

func activitySortColumns(alias string) map[string]string {
	return map[string]string{
		"id": alias + ".id", "title": alias + ".title",
		"description": alias + ".description", "amount": alias + ".amount",
		"date": alias + ".date", "source": alias + ".source",
		"createdat": alias + ".created_at", "editcount": alias + ".edit_count",
		"categorizationchanges": alias + ".categorization_changes",
		"confidencescore":       alias + ".confidence_score",
		"recurring":             alias + ".recurring",
		"recurrencepattern":     alias + ".recurrence_pattern",
	}
}
