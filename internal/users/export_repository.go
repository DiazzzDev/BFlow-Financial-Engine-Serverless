package users

import (
	"context"
	"fmt"
)

const exportWalletsSQL = `SELECT w.id::text,w.name,w.description,w.currency::text,w.balance::text,w.initial_value::text,
	wu.role::text,wu.is_default,wu.created_at FROM wallet_users wu JOIN wallets w ON w.id=wu.wallet_id
	WHERE wu.user_id=$1::uuid`

const exportExpensesSQL = `SELECT e.id::text,e.title,e.description,e.amount::text,e.date::text,e.wallet_id::text,
	e.category_id::text,c.name,e.source,e.created_at,e.recurring,e.recurrence_pattern
	FROM expenses e LEFT JOIN categories c ON c.id=e.category_id WHERE e.user_id=$1::uuid
	ORDER BY e.date ASC,e.created_at ASC`

const exportIncomesSQL = `SELECT i.id::text,i.title,i.description,i.amount::text,i.date::text,i.wallet_id::text,
	i.category_id::text,c.name,i.source,i.created_at,i.recurring,i.recurrence_pattern
	FROM incomes i LEFT JOIN categories c ON c.id=i.category_id WHERE i.user_id=$1::uuid
	ORDER BY i.date ASC,i.created_at ASC`

func loadExportWallets(ctx context.Context, repository *PostgresRepository, userID string) ([]ExportWallet, error) {
	rows, err := repository.db.Query(ctx, exportWalletsSQL, userID)
	if err != nil {
		return nil, fmt.Errorf("query exported wallet memberships: %w", err)
	}
	defer rows.Close()
	wallets := make([]ExportWallet, 0)
	for rows.Next() {
		var wallet ExportWallet
		var balance, initialValue string
		if err := rows.Scan(&wallet.ID, &wallet.Name, &wallet.Description, &wallet.Currency, &balance,
			&initialValue, &wallet.Role, &wallet.Default, &wallet.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan exported wallet membership: %w", err)
		}
		wallet.Balance, wallet.InitialValue = exportNumber(balance), exportNumber(initialValue)
		wallets = append(wallets, wallet)
	}
	return wallets, rows.Err()
}

func loadExportTransactions(ctx context.Context, repository *PostgresRepository, userID, table string) ([]ExportTransaction, error) {
	query := exportExpensesSQL
	if table == "incomes" {
		query = exportIncomesSQL
	}
	rows, err := repository.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query exported %s: %w", table, err)
	}
	defer rows.Close()
	return scanExportTransactions(rows)
}

func scanExportTransactions(rows exportRows) ([]ExportTransaction, error) {
	transactions := make([]ExportTransaction, 0)
	for rows.Next() {
		var item ExportTransaction
		var amount string
		if err := rows.Scan(&item.ID, &item.Title, &item.Description, &amount, &item.Date, &item.WalletID,
			&item.CategoryID, &item.CategoryName, &item.Source, &item.CreatedAt, &item.Recurring, &item.RecurrencePattern); err != nil {
			return nil, fmt.Errorf("scan exported transaction: %w", err)
		}
		item.Amount = exportNumber(amount)
		transactions = append(transactions, item)
	}
	return transactions, rows.Err()
}

type exportRows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}
