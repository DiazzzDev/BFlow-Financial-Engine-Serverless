package dashboard

import (
	"context"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/jackc/pgx/v5/pgtype"
)

const dashboardBudgetRowsSQL = "SELECT b.id::text, b.wallet_id::text, w.name, " +
	"b.category_id::text, c.name, b.scope::text, b.period::text, b.start_date::text, " +
	"b.amount::text, b.currency::text, b.threshold_warning, b.threshold_critical, " +
	"b.created_at, b.updated_at, b.last_alert_status::text, NULL::text AS spent " +
	"FROM budgets b LEFT JOIN wallets w ON w.id = b.wallet_id " +
	"LEFT JOIN categories c ON c.id = b.category_id WHERE b.user_id = $1::uuid"

const dashboardBudgetSpentSQL = "WITH budget_periods AS (SELECT * FROM " +
	"jsonb_to_recordset($1::jsonb) AS p(budget_id uuid, start_date date, end_date date, " +
	"scope text, wallet_id uuid, category_id uuid, user_id uuid, currency text)) " +
	"SELECT p.budget_id::text, COALESCE(SUM(e.amount), 0)::text " +
	"FROM budget_periods p LEFT JOIN expenses e ON e.date BETWEEN p.start_date AND p.end_date AND (" +
	"(p.scope = 'WALLET' AND e.wallet_id = p.wallet_id) OR " +
	"(p.scope = 'WALLET_CATEGORY' AND e.wallet_id = p.wallet_id AND e.category_id = p.category_id) OR " +
	"(p.scope = 'CATEGORY_GLOBAL' AND e.category_id = p.category_id AND EXISTS (" +
	"SELECT 1 FROM wallet_users wu JOIN wallets budget_wallet ON budget_wallet.id = wu.wallet_id " +
	"WHERE wu.user_id = p.user_id AND budget_wallet.currency::text = p.currency AND wu.wallet_id = e.wallet_id))) " +
	"GROUP BY p.budget_id"

func (repository *postgresRepository) BudgetHealthRows(ctx context.Context, userID string) ([]BudgetRow, error) {
	rows, err := repository.database.Query(ctx, dashboardBudgetRowsSQL, userID)
	if err != nil {
		return nil, &repositoryError{operation: "query dashboard budgets", cause: err}
	}
	items, err := mapBudgetRows(rows)
	if err != nil || len(items) == 0 {
		return items, err
	}
	query, args, err := budgetHealthQuery(items, userID)
	if err != nil {
		return nil, err
	}
	spentRows, err := repository.database.Query(ctx, query, args...)
	if err != nil {
		return nil, &repositoryError{operation: "query dashboard budget spending", cause: err}
	}
	spentByID, err := mapBudgetSpent(spentRows)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Spent = spentByID[items[index].ID]
	}
	return items, nil
}

func budgetHealthQuery(items []BudgetRow, userID string) (string, []any, error) {
	periods := make([]budgetHealthPeriod, 0, len(items))
	for _, item := range items {
		start, err := time.Parse("2006-01-02", item.StartDate)
		if err != nil {
			return "", nil, &calculationError{operation: "parse dashboard budget start date", cause: err}
		}
		end, err := budgetPeriodEnd(start, item.Period)
		if err != nil {
			return "", nil, &calculationError{operation: "calculate dashboard budget period", cause: err}
		}
		periods = append(periods, budgetHealthPeriod{
			BudgetID: item.ID, StartDate: item.StartDate, EndDate: end.Format("2006-01-02"),
			Scope: item.Scope, WalletID: item.WalletID, CategoryID: item.CategoryID,
			UserID: userID, Currency: item.Currency,
		})
	}
	payload, err := json.Marshal(periods)
	if err != nil {
		return "", nil, &calculationError{operation: "encode dashboard budget periods", cause: err}
	}
	return dashboardBudgetSpentSQL, []any{string(payload)}, nil
}

type budgetHealthPeriod struct {
	BudgetID   string  `json:"budget_id"`
	StartDate  string  `json:"start_date"`
	EndDate    string  `json:"end_date"`
	Scope      string  `json:"scope"`
	WalletID   *string `json:"wallet_id"`
	CategoryID *string `json:"category_id"`
	UserID     string  `json:"user_id"`
	Currency   string  `json:"currency"`
}

func mapBudgetRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]BudgetRow, error) {
	defer rows.Close()
	items := make([]BudgetRow, 0)
	for rows.Next() {
		item, err := scanBudgetRow(rows)
		if err != nil {
			return nil, &repositoryError{operation: "scan dashboard budget", cause: err}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate dashboard budgets", cause: err}
	}
	return items, nil
}

func mapBudgetSpent(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) (map[string]money.Decimal, error) {
	defer rows.Close()
	spent := make(map[string]money.Decimal)
	for rows.Next() {
		var id string
		var amount money.Decimal
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, &repositoryError{operation: "scan dashboard budget spending", cause: err}
		}
		spent[id] = amount
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate dashboard budget spending", cause: err}
	}
	return spent, nil
}

func scanBudgetRow(row interface{ Scan(...any) error }) (BudgetRow, error) {
	var item BudgetRow
	var walletID, walletName, categoryID, categoryName pgtype.Text
	if err := row.Scan(
		&item.ID, &walletID, &walletName, &categoryID, &categoryName,
		&item.Scope, &item.Period, &item.StartDate, &item.Amount,
		&item.Currency, &item.ThresholdWarning, &item.ThresholdCritical,
		&item.CreatedAt, &item.UpdatedAt, &item.LastAlertStatus, &item.Spent,
	); err != nil {
		return BudgetRow{}, err
	}
	item.WalletID = textPointer(walletID)
	item.WalletName = textPointer(walletName)
	item.CategoryID = textPointer(categoryID)
	item.CategoryName = textPointer(categoryName)
	return item, nil
}
