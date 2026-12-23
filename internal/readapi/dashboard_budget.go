package readapi

import (
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/jackc/pgx/v5/pgtype"
)

type budgetResponse struct {
	BudgetLimit decimalNumber
	Spent       decimalNumber
	Remaining   decimalNumber
	Percentage  int
	Status      string
}

type budgetRow struct {
	ID                string
	WalletID          *string
	WalletName        *string
	CategoryID        *string
	CategoryName      *string
	Scope             string
	Period            string
	StartDate         string
	Amount            decimalNumber
	Currency          string
	ThresholdWarning  int
	ThresholdCritical int
	LastAlertStatus   string
	Spent             decimalNumber
	CreatedAt         time.Time
	UpdatedAt         time.Time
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

func calculateBudget(row budgetRow) (budgetResponse, error) {
	amount, ok := new(big.Rat).SetString(string(row.Amount))
	if !ok || amount.Sign() <= 0 {
		return budgetResponse{}, fmt.Errorf("budget %s has a non-positive amount", row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(row.Spent))
	if !ok {
		return budgetResponse{}, fmt.Errorf("budget %s has an invalid spent amount", row.ID)
	}
	percentageScaled := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	percentageScaled.Quo(percentageScaled, amount)
	roundedPercentage, err := money.RoundToInt(percentageScaled, money.HalfUp)
	if err != nil {
		return budgetResponse{}, fmt.Errorf("round budget percentage: %w", err)
	}
	percentage := roundedPercentage / 100
	remaining := new(big.Rat).Sub(amount, spent)
	if remaining.Sign() < 0 {
		remaining.SetInt64(0)
	}
	status := "OK"
	if percentage >= 100 {
		status = "EXCEEDED"
	} else if percentage >= row.ThresholdCritical {
		status = "CRITICAL"
	} else if percentage >= row.ThresholdWarning {
		status = "WARNING"
	}
	return budgetResponse{
		BudgetLimit: row.Amount, Spent: row.Spent,
		Remaining: decimalNumber(remaining.FloatString(2)), Percentage: percentage,
		Status: status,
	}, nil
}
