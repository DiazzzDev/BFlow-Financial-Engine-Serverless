package budgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const budgetPlanFeatureSQL = `
	SELECT pf.enabled, pf."limit", f.name
	FROM subscriptions s
	JOIN plan_features pf ON pf.plan_id=s.plan_id
	JOIN features f ON f.id=pf.feature_id
	WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE') AND f.code='BUDGETS'
	ORDER BY CASE s.status WHEN 'ACTIVE' THEN 0 ELSE 1 END LIMIT 1`

func enforceBudgetPlanLimit(ctx context.Context, tx pgx.Tx, userID string) error {
	var enabled bool
	var limit pgtype.Int4
	var name string
	err := tx.QueryRow(ctx, budgetPlanFeatureSQL, userID).Scan(&enabled, &limit, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Usuario sin suscripción activa.", err)
	}
	if err != nil {
		return fmt.Errorf("resolve budget plan feature: %w", err)
	}
	if !enabled {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Tu plan no incluye "+name+".", nil)
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM budgets WHERE user_id=$1::uuid`, userID).Scan(&count); err != nil {
		return fmt.Errorf("count owned budgets for plan: %w", err)
	}
	if limit.Valid && count >= int64(limit.Int32) {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", fmt.Sprintf("Alcanzaste el límite de %d %s.", limit.Int32, name), nil)
	}
	return nil
}

func validateBudgetRelations(ctx context.Context, tx pgx.Tx, userID string, input BudgetWriteInput) error {
	if input.WalletID != nil {
		var walletCurrency string
		err := tx.QueryRow(ctx, `
			SELECT w.currency FROM wallets w JOIN wallet_users wu ON wu.wallet_id=w.id
			WHERE w.id=$1::uuid AND wu.user_id=$2::uuid`, *input.WalletID, userID).Scan(&walletCurrency)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewAPIError(403, "WALLET_ACCESS_DENIED", "You do not have access to this wallet", err)
		}
		if err != nil {
			return fmt.Errorf("validate budget wallet access: %w", err)
		}
		if input.Currency != walletCurrency {
			return httpx.NewAPIError(400, "BAD_REQUEST", "Budget currency must match the wallet currency.", nil)
		}
	}
	if input.CategoryID != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM categories WHERE id=$1::uuid)`, *input.CategoryID).Scan(&exists); err != nil {
			return fmt.Errorf("check budget category: %w", err)
		}
		if !exists {
			return httpx.NewAPIError(400, "BAD_REQUEST", "Category was not found.", nil)
		}
	}
	return nil
}

func rejectBudgetOverlap(ctx context.Context, tx pgx.Tx, userID string, input BudgetWriteInput, except string) error {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM budgets
		 WHERE user_id=$1::uuid AND ($2='' OR id::text<>$2) AND period=$3 AND scope=$4
		   AND wallet_id IS NOT DISTINCT FROM $5::uuid
		   AND category_id IS NOT DISTINCT FROM $6::uuid)`,
		userID, except, input.Period, input.Scope, input.WalletID, input.CategoryID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check overlapping budget: %w", err)
	}
	if exists {
		return httpx.NewAPIError(409, "CONFLICT", "A budget already exists for this scope and period.", nil)
	}
	return nil
}

func loadBudgetWriteRow(ctx context.Context, query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, userID string) (Row, error) {
	row, err := scanRow(query.QueryRow(ctx, budgetByIDSQL, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, ErrBudgetNotFound
	}
	if err != nil {
		return Row{}, fmt.Errorf("load written budget: %w", err)
	}
	return row, nil
}

//nolint:gocyclo // Each nullable update field follows the existing SQL patch semantics.
func mergeBudgetWrite(current Row, input BudgetWriteInput) BudgetWriteInput {
	if input.Amount == "" {
		input.Amount = current.Amount
	}
	if input.Period == "" {
		input.Period = current.Period
	}
	if input.StartDate == "" {
		input.StartDate = current.StartDate
	}
	if input.ThresholdWarning == 0 {
		input.ThresholdWarning = current.ThresholdWarning
	}
	if input.ThresholdCritical == 0 {
		input.ThresholdCritical = current.ThresholdCritical
	}
	if input.Scope == "" {
		input.Scope = current.Scope
	}
	if input.WalletID == nil {
		input.WalletID = current.WalletID
	}
	if input.CategoryID == nil && input.Scope == current.Scope {
		input.CategoryID = current.CategoryID
	}
	if input.Currency == "" {
		input.Currency = current.Currency
	}
	if input.Scope == "WALLET" {
		input.CategoryID = nil
	}
	if input.Scope == "CATEGORY_GLOBAL" {
		input.WalletID = nil
	}
	return input
}
