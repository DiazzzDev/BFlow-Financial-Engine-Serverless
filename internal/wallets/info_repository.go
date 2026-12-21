package wallets

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const walletInformationSQL = `
	SELECT
		(SELECT max(activity.created_at) FROM (
			SELECT created_at FROM expenses WHERE wallet_id = $1::uuid
			UNION ALL
			SELECT created_at FROM incomes WHERE wallet_id = $1::uuid
			UNION ALL
			SELECT created_at FROM transfer
			WHERE from_wallet_id = $1::uuid OR to_wallet_id = $1::uuid
		) activity),
		(SELECT title FROM expenses WHERE wallet_id = $1::uuid
		 ORDER BY amount DESC LIMIT 1),
		(SELECT amount FROM expenses WHERE wallet_id = $1::uuid
		 ORDER BY amount DESC LIMIT 1),
		(SELECT coalesce(sum(amount), 0)::text FROM expenses
		 WHERE wallet_id = $1::uuid AND date BETWEEN $2 AND $3),
		(SELECT (
			(SELECT count(*) FROM expenses WHERE wallet_id = $1::uuid) +
			(SELECT count(*) FROM incomes WHERE wallet_id = $1::uuid) +
			(SELECT count(*) FROM transfer
			 WHERE from_wallet_id = $1::uuid OR to_wallet_id = $1::uuid)
		)::bigint),
		(SELECT initial_value::text FROM wallets WHERE id = $1::uuid)
	WHERE EXISTS (
	    SELECT 1 FROM wallet_users access
	    WHERE access.wallet_id = $1::uuid AND access.user_id = $4::uuid
	)
`

const upcomingWalletTransactionsSQL = `
	SELECT title, amount::text, type::text, next_execution_date::text
	FROM recurring_transactions
	WHERE wallet_id = $1::uuid AND active = true
	  AND next_execution_date >= $2::date
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $3::uuid
	  )
	ORDER BY next_execution_date ASC
	LIMIT 3
`

func (repository *postgresRepository) WalletInfo(ctx context.Context, query WalletInfoQuery) (WalletInfo, error) {
	item, err := repository.loadWalletInformation(ctx, query)
	if err != nil {
		return WalletInfo{}, err
	}
	upcoming, err := repository.loadUpcomingTransactions(ctx, query)
	if err != nil {
		return WalletInfo{}, err
	}
	item.Upcoming = upcoming
	return item, nil
}

func (repository *postgresRepository) loadWalletInformation(ctx context.Context, query WalletInfoQuery) (WalletInfo, error) {
	var item WalletInfo
	var lastActivity pgtype.Timestamptz
	var highestExpense pgtype.Text
	var highestExpenseAmount pgtype.Numeric
	err := repository.database.QueryRow(ctx, walletInformationSQL,
		query.WalletID, query.FirstDay.Format("2006-01-02"),
		query.LastDay.Format("2006-01-02"), query.UserID,
	).Scan(&lastActivity, &highestExpense, &highestExpenseAmount,
		&item.ExpensesThisMonth, &item.Transactions, &item.InitialValue)
	if errors.Is(err, pgx.ErrNoRows) {
		return WalletInfo{}, ErrWalletNotAccessible
	}
	if err != nil {
		return WalletInfo{}, &repositoryError{operation: "query wallet information", cause: err}
	}
	setWalletInformationPointers(&item, lastActivity, highestExpense)
	if err := setHighestExpenseAmount(&item, highestExpenseAmount); err != nil {
		return WalletInfo{}, err
	}
	return item, nil
}

func setWalletInformationPointers(item *WalletInfo, lastActivity pgtype.Timestamptz, highestExpense pgtype.Text) {
	if lastActivity.Valid {
		value := timex.InstantTime(lastActivity.Time)
		item.LastActivity = &value
	}
	if highestExpense.Valid {
		item.HighestExpense = &highestExpense.String
	}
}

func setHighestExpenseAmount(item *WalletInfo, amount pgtype.Numeric) error {
	if !amount.Valid {
		return nil
	}
	value, err := amount.Value()
	if err != nil {
		return &repositoryError{operation: "decode highest wallet expense amount", cause: err}
	}
	text, err := numericText(value)
	if err != nil {
		return &repositoryError{operation: "format highest wallet expense amount", cause: err}
	}
	decimal := money.Decimal(text)
	item.HighestExpenseAmount = &decimal
	return nil
}

func (repository *postgresRepository) loadUpcomingTransactions(ctx context.Context, query WalletInfoQuery) ([]Upcoming, error) {
	rows, err := repository.database.Query(ctx, upcomingWalletTransactionsSQL,
		query.WalletID, query.Today.Format("2006-01-02"), query.UserID,
	)
	if err != nil {
		return nil, &repositoryError{operation: "query upcoming wallet transactions", cause: err}
	}
	defer rows.Close()
	return scanUpcomingTransactions(rows)
}

func scanUpcomingTransactions(rows pgx.Rows) ([]Upcoming, error) {
	items := make([]Upcoming, 0)
	for rows.Next() {
		var item Upcoming
		if err := rows.Scan(&item.Title, &item.Amount, &item.Type, &item.NextExecutionDate); err != nil {
			return nil, &repositoryError{operation: "scan upcoming wallet transaction", cause: err}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate upcoming wallet transactions", cause: err}
	}
	return items, nil
}

func numericText(value any) (string, error) {
	switch number := value.(type) {
	case string:
		return number, nil
	case []byte:
		return string(number), nil
	default:
		return "", fmt.Errorf("unexpected pgx numeric value type %T", value)
	}
}
