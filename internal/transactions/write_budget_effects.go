package transactions

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type budgetEffect struct {
	ID, UserID, WalletID, Period, Amount, StartDate, Scope, CategoryID, LastStatus, Currency string
	Warning, Critical                                                                        int
}

func evaluateExpenseBudgets(ctx context.Context, tx idempotency.Transaction, walletID string, categoryID *string) error {
	budgets, err := loadAffectedBudgets(ctx, tx, walletID, categoryID)
	if err != nil {
		return err
	}
	for _, budget := range budgets {
		if err := evaluateBudget(ctx, tx, budget); err != nil {
			return err
		}
	}
	return nil
}

func loadAffectedBudgets(ctx context.Context, tx idempotency.Transaction, walletID string, categoryID *string) ([]budgetEffect, error) {
	rows, err := tx.Query(ctx, affectedBudgetsSQL, walletID, categoryID)
	if err != nil {
		return nil, fmt.Errorf("query affected budgets: %w", err)
	}
	defer rows.Close()
	budgets := make([]budgetEffect, 0)
	for rows.Next() {
		var budget budgetEffect
		if err := rows.Scan(&budget.ID, &budget.UserID, &budget.WalletID, &budget.Period, &budget.Amount,
			&budget.StartDate, &budget.Scope, &budget.CategoryID, &budget.LastStatus, &budget.Currency,
			&budget.Warning, &budget.Critical); err != nil {
			return nil, fmt.Errorf("scan affected budget: %w", err)
		}
		budgets = append(budgets, budget)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate affected budgets: %w", err)
	}
	return budgets, nil
}

func evaluateBudget(ctx context.Context, tx idempotency.Transaction, budget budgetEffect) error {
	start, err := time.Parse("2006-01-02", budget.StartDate)
	if err != nil {
		return fmt.Errorf("parse budget start date: %w", err)
	}
	end := budgetPeriodEnd(start, budget.Period)
	today := businessToday()
	spent, err := budgetSpent(ctx, tx, budget, start, end)
	if err != nil {
		return err
	}
	status, percentage := budgetStatus(spent, budget.Amount, budget.Warning, budget.Critical)
	todayText := today.Format("2006-01-02")
	startText, endText := start.Format("2006-01-02"), end.Format("2006-01-02")
	if todayText > endText {
		if status != "EXCEEDED" {
			if err := budgetSuccessNotifications(ctx, tx, budget, spent, percentage); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, resetBudgetPeriodSQL, budget.ID, todayText)
		return err
	}
	if todayText < startText || todayText == endText {
		return nil
	}
	if status != budget.LastStatus && status != "OK" {
		if err := createBudgetAlert(ctx, tx, budget.UserID, status, percentage); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, updateBudgetAlertStatusSQL, budget.ID, status); err != nil {
		return fmt.Errorf("update budget alert status: %w", err)
	}
	return nil
}

func budgetPeriodEnd(start time.Time, period string) time.Time {
	switch period {
	case "DAILY":
		return start.AddDate(0, 0, 1)
	case "WEEKLY":
		return start.AddDate(0, 0, 7)
	case "YEARLY":
		return timex.AddYearsClamped(start, 1)
	default:
		return timex.AddMonthsClamped(start, 1)
	}
}

func budgetSpent(ctx context.Context, tx idempotency.Transaction, budget budgetEffect, start, end time.Time) (string, error) {
	var spent string
	err := tx.QueryRow(ctx, budgetSpendSQL, start.Format("2006-01-02"), end.Format("2006-01-02"),
		budget.WalletID, budget.UserID, budget.Currency, budget.CategoryID).Scan(&spent)
	if err != nil {
		return "", fmt.Errorf("sum budget expenses: %w", err)
	}
	return spent, nil
}

func budgetStatus(spentText, amountText string, warning, critical int) (string, int) {
	spent, _ := new(big.Rat).SetString(spentText)
	amount, _ := new(big.Rat).SetString(amountText)
	ratio := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	ratio.Quo(ratio, amount)
	integer, remainder := new(big.Int).QuoRem(ratio.Num(), ratio.Denom(), new(big.Int))
	if new(big.Int).Abs(remainder).Mul(new(big.Int).Abs(remainder), big.NewInt(2)).Cmp(ratio.Denom()) >= 0 {
		if ratio.Sign() < 0 {
			integer.Sub(integer, big.NewInt(1))
		} else {
			integer.Add(integer, big.NewInt(1))
		}
	}
	percentage := int(new(big.Int).Quo(integer, big.NewInt(100)).Int64())
	status := "OK"
	switch {
	case percentage >= 100:
		status = "EXCEEDED"
	case percentage >= critical:
		status = "CRITICAL"
	case percentage >= warning:
		status = "WARNING"
	}
	return status, percentage
}

func createBudgetAlert(ctx context.Context, tx idempotency.Transaction, userID, status string, percentage int) error {
	title, message := "Budget warning", fmt.Sprintf("You have used %d%% of your budget", percentage)
	switch status {
	case "CRITICAL":
		title = "Budget critical"
	case "EXCEEDED":
		title, message = "Budget exceeded", "You exceeded your budget"
	}
	var notification effects.Notification
	err := tx.QueryRow(ctx, insertBudgetNotificationSQL, userID, "BUDGET_"+status, title, message).Scan(
		&notification.ID, &notification.UserID, &notification.Type, &notification.Title, &notification.Message)
	if err != nil {
		return fmt.Errorf("insert budget notification: %w", err)
	}
	effects.Add(ctx, notification)
	if err := effects.BeforeCommit(ctx, notification); err != nil {
		return fmt.Errorf("send budget alert email before commit: %w", err)
	}
	return nil
}

func budgetSuccessNotifications(ctx context.Context, tx idempotency.Transaction, budget budgetEffect, spent string, percentage int) error {
	if budget.WalletID == "" {
		return insertBudgetSuccess(ctx, tx, budget.UserID)
	}
	var walletName string
	var members int
	if err := tx.QueryRow(ctx, walletBudgetMembersSQL, budget.WalletID).Scan(&walletName, &members); err != nil {
		return err
	}
	if members < 2 {
		return insertBudgetSuccess(ctx, tx, budget.UserID)
	}
	return insertGroupBudgetNotifications(ctx, tx, budget, walletName, spent, percentage)
}

func insertBudgetSuccess(ctx context.Context, tx idempotency.Transaction, userID string) error {
	var notification effects.Notification
	err := tx.QueryRow(ctx, insertBudgetNotificationSQL, userID, "BUDGET_SUCCESS", "Budget Completed!",
		"You successfully stayed within your budget").Scan(
		&notification.ID, &notification.UserID, &notification.Type, &notification.Title, &notification.Message)
	if err != nil {
		return fmt.Errorf("insert budget success notification: %w", err)
	}
	effects.Add(ctx, notification)
	if err := effects.BeforeCommit(ctx, notification); err != nil {
		return fmt.Errorf("send budget completion email before commit: %w", err)
	}
	return nil
}

func insertGroupBudgetNotifications(ctx context.Context, tx idempotency.Transaction, budget budgetEffect, walletName, spent string, percentage int) error {
	rows, err := tx.Query(ctx, insertGroupBudgetNotificationsSQL, budget.WalletID)
	if err != nil {
		return fmt.Errorf("insert group budget notifications: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var notification effects.Notification
		if err := rows.Scan(&notification.ID, &notification.UserID, &notification.Type, &notification.Title, &notification.Message); err != nil {
			return fmt.Errorf("scan group budget notification: %w", err)
		}
		notification.WalletName, notification.BudgetLimit = walletName, budget.Amount
		notification.Spent, notification.Percentage = spent, percentage
		effects.Add(ctx, notification)
		if err := effects.BeforeCommit(ctx, notification); err != nil {
			return fmt.Errorf("send group budget email before commit: %w", err)
		}
	}
	return rows.Err()
}
