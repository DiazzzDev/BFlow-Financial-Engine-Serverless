package budgets

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Repository is the public type used by this package.
type Repository interface {
	List(context.Context, string, Filter, paging.Request) ([]Row, int64, error)
	WalletBudgets(context.Context, string, string) ([]Row, error)
	Budget(context.Context, string, string) (Row, error)
	RequireBudgetOwner(context.Context, string, string) error
	Activity(context.Context, string, Row, time.Time, time.Time) (Activity, error)
}

type postgresRepository struct {
	database pg.Queryer
}

// NewRepository constructs a new Repository.
func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

const budgetRowSelect = `
	SELECT b.id::text, b.wallet_id::text, w.name,
	       b.category_id::text, c.name, b.scope::text, b.period::text,
	       b.start_date::text, b.amount::text, b.currency::text,
	       b.threshold_warning, b.threshold_critical, b.created_at,
	       b.updated_at, b.last_alert_status::text,
	       coalesce((
	           SELECT sum(e.amount)
	           FROM expenses e
	           WHERE e.date BETWEEN b.start_date AND
	               CASE b.period
	                   WHEN 'DAILY' THEN (b.start_date + interval '1 day')::date
	                   WHEN 'WEEKLY' THEN (b.start_date + interval '1 week')::date
	                   WHEN 'MONTHLY' THEN (b.start_date + interval '1 month')::date
	                   WHEN 'YEARLY' THEN (b.start_date + interval '1 year')::date
	               END
	             AND (
	                 (b.scope = 'WALLET' AND e.wallet_id = b.wallet_id)
	                 OR (b.scope = 'WALLET_CATEGORY'
	                     AND e.wallet_id = b.wallet_id
	                     AND e.category_id = b.category_id)
	                 OR (b.scope = 'CATEGORY_GLOBAL'
	                     AND e.category_id = b.category_id
	                     AND e.wallet_id IN (
	                         SELECT wu.wallet_id
	                         FROM wallet_users wu
	                         JOIN wallets budget_wallet ON budget_wallet.id = wu.wallet_id
	                         WHERE wu.user_id = b.user_id
	                           AND budget_wallet.currency = b.currency
	                     ))
	             )
	       ), 0)::text AS spent
	FROM budgets b
	LEFT JOIN wallets w ON w.id = b.wallet_id
	LEFT JOIN categories c ON c.id = b.category_id
`

const budgetListRowSelect = `
	SELECT b.id::text, b.wallet_id::text, w.name,
	       b.category_id::text, c.name, b.scope::text, b.period::text,
	       b.start_date::text, b.amount::text, b.currency::text,
	       b.threshold_warning, b.threshold_critical, b.created_at,
	       b.updated_at, b.last_alert_status::text, NULL::text AS spent
	FROM budgets b
	LEFT JOIN wallets w ON w.id = b.wallet_id
	LEFT JOIN categories c ON c.id = b.category_id
`

const budgetListFilterSQL = `
	WHERE b.user_id = $1::uuid
	  AND ($2::boolean = false OR lower(coalesce(w.name, '')) LIKE $3
	       OR lower(coalesce(c.name, '')) LIKE $3)
	  AND ($4::uuid IS NULL OR b.wallet_id = $4::uuid)
	  AND ($5::uuid IS NULL OR b.category_id = $5::uuid)
	  AND ($6::text IS NULL OR b.scope::text = $6)
	  AND ($7::text IS NULL OR b.period::text = $7)
	  AND ($8::text IS NULL OR b.last_alert_status::text = $8)
`

const budgetCountSQL = `
	SELECT count(*)
	FROM budgets b
	LEFT JOIN wallets w ON w.id=b.wallet_id
	LEFT JOIN categories c ON c.id=b.category_id
` + budgetListFilterSQL

const budgetListPageSQL = " LIMIT $9 OFFSET $10"

const budgetWalletRowsSQL = budgetRowSelect + `
	WHERE b.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

const budgetByIDSQL = budgetRowSelect + `
	WHERE b.id = $1::uuid AND b.user_id = $2::uuid
`

const budgetOwnerExistsSQL = `
	SELECT EXISTS (SELECT 1 FROM budgets WHERE id = $1::uuid AND user_id = $2::uuid)
`

func (repository *postgresRepository) List(ctx context.Context, userID string, filter Filter, page paging.Request) ([]Row, int64, error) {
	args := budgetListArgs(userID, filter)
	var total int64
	if err := repository.database.QueryRow(ctx, budgetCountSQL, args...).Scan(&total); err != nil {
		return nil, 0, &repositoryError{operation: "count user budgets", cause: err}
	}
	order, err := paging.SQLOrder(page.Sort, budgetSortColumns())
	if err != nil {
		return nil, 0, &invalidSortError{cause: err}
	}
	queryArgs := append(append([]any(nil), args...), page.Size, page.Number*page.Size)
	rows, err := repository.database.Query(ctx, budgetListRowSelect+budgetListFilterSQL+order+budgetListPageSQL, queryArgs...)
	if err != nil {
		return nil, 0, &repositoryError{operation: "query user budgets", cause: err}
	}
	items, err := mapRows(rows)
	return items, total, err
}

func budgetListArgs(userID string, filter Filter) []any {
	pattern := "%" + strings.ToLower(filter.Query) + "%"
	return []any{userID, filter.Query != "", pattern, filter.WalletID, filter.CategoryID,
		filter.Scope, filter.Period, filter.Status}
}

func (repository *postgresRepository) WalletBudgets(ctx context.Context, userID, walletID string) ([]Row, error) {
	rows, err := repository.database.Query(ctx, budgetWalletRowsSQL, walletID, userID)
	if err != nil {
		return nil, &repositoryError{operation: "query wallet budgets", cause: err}
	}
	return mapRows(rows)
}

func (repository *postgresRepository) Budget(ctx context.Context, budgetID, userID string) (Row, error) {
	row, err := scanRow(repository.database.QueryRow(ctx, budgetByIDSQL, budgetID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, ErrBudgetNotFound
	}
	if err != nil {
		return Row{}, &repositoryError{operation: "query owned budget", cause: err}
	}
	return row, nil
}

func (repository *postgresRepository) RequireBudgetOwner(ctx context.Context, budgetID, userID string) error {
	var exists bool
	err := repository.database.QueryRow(ctx, budgetOwnerExistsSQL, budgetID, userID).Scan(&exists)
	if err != nil {
		return &repositoryError{operation: "check budget ownership", cause: err}
	}
	if !exists {
		return ErrBudgetNotFound
	}
	return nil
}

func mapRows(rows pgx.Rows) ([]Row, error) {
	defer rows.Close()
	items := make([]Row, 0)
	for rows.Next() {
		row, err := scanRow(rows)
		if err != nil {
			return nil, &repositoryError{operation: "scan budget row", cause: err}
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate budget rows", cause: err}
	}
	return items, nil
}

func scanRow(row interface{ Scan(...any) error }) (Row, error) {
	var item Row
	var walletID, walletName, categoryID, categoryName pgtype.Text
	err := row.Scan(
		&item.ID, &walletID, &walletName, &categoryID, &categoryName,
		&item.Scope, &item.Period, &item.StartDate, &item.Amount,
		&item.Currency, &item.ThresholdWarning, &item.ThresholdCritical,
		&item.CreatedAt, &item.UpdatedAt, &item.LastAlertStatus, &item.Spent,
	)
	if err != nil {
		return Row{}, err
	}
	item.WalletID = textPointer(walletID)
	item.WalletName = textPointer(walletName)
	item.CategoryID = textPointer(categoryID)
	item.CategoryName = textPointer(categoryName)
	return item, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func budgetSortColumns() map[string]string {
	return map[string]string{
		"id": "b.id", "walletid": "b.wallet_id", "period": "b.period",
		"amount": "b.amount", "currency": "b.currency",
		"thresholdwarning": "b.threshold_warning", "thresholdcritical": "b.threshold_critical",
		"startdate": "b.start_date", "scope": "b.scope",
		"lastalertstatus": "b.last_alert_status", "createdat": "b.created_at",
		"updatedat": "b.updated_at", "wallet.name": "w.name", "category.name": "c.name",
	}
}
