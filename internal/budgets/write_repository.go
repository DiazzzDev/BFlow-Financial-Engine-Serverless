package budgets

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type writeDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresWriteRepository struct {
	database writeDatabase
	beginner pg.Beginner
}

// NewWriteRepository constructs a new WriteRepository.
func NewWriteRepository(database writeDatabase, beginner pg.Beginner) WriteRepository {
	return &postgresWriteRepository{database: database, beginner: beginner}
}

const resolveActiveUserSQL = `SELECT id::text, status FROM users WHERE cognito_sub = $1`
const createBudgetWriteSQL = `
	INSERT INTO budgets (id, wallet_id, user_id, period, amount, currency,
	 threshold_warning, threshold_critical, start_date, scope, category_id,
	 last_alert_status, created_at, updated_at)
	VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4::numeric, $5,
	 $6, $7, $8::date, $9, $10::uuid, 'OK', now(), now())
	RETURNING id::text`
const updateBudgetWriteSQL = `
	UPDATE budgets SET wallet_id=$3::uuid, period=$4::text, amount=$5::numeric,
	 currency=$6::text, threshold_warning=$7::integer, threshold_critical=$8::integer,
	 start_date=$9::date, scope=$10::text, category_id=$11::uuid,
	 last_alert_status=CASE WHEN amount IS DISTINCT FROM $5::numeric
	 OR period::text IS DISTINCT FROM $4::text
	 OR start_date IS DISTINCT FROM $9::date
	 OR scope::text IS DISTINCT FROM $10::text
	 OR category_id IS DISTINCT FROM $11::uuid
	 OR wallet_id IS DISTINCT FROM $3::uuid
	 OR currency::text IS DISTINCT FROM $6::text
	 THEN 'OK' ELSE last_alert_status END, updated_at=now()
	WHERE id=$1::uuid AND user_id=$2::uuid RETURNING id::text`
const deleteBudgetWriteSQL = `DELETE FROM budgets WHERE id=$1::uuid AND user_id=$2::uuid`
const writeAuditSQL = `
	INSERT INTO audit_records (id,user_id,actor_type,source,http_method,path,
	 resource_type,http_status,result,created_at)
	VALUES (gen_random_uuid(),$1::uuid,'USER','WEB',$2,$3,'BUDGETS',$4,$5,now())`

func (repository *postgresWriteRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, resolveActiveUserSQL, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve active budget user: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresWriteRepository) CreateBudget(ctx context.Context, userID string, input BudgetWriteInput) (result Row, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		if err := enforceBudgetPlanLimit(ctx, tx, userID); err != nil {
			return err
		}
		if err := validateBudgetRelations(ctx, tx, userID, input); err != nil {
			return err
		}
		if err := rejectBudgetOverlap(ctx, tx, userID, input, ""); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, createBudgetWriteSQL, input.WalletID, userID, input.Period, input.Amount,
			input.Currency, input.ThresholdWarning, input.ThresholdCritical, input.StartDate, input.Scope, input.CategoryID).Scan(&id); err != nil {
			return fmt.Errorf("insert budget: %w", err)
		}
		result, err = loadBudgetWriteRow(ctx, tx, id, userID)
		return err
	})
	return result, err
}

func (repository *postgresWriteRepository) UpdateBudget(ctx context.Context, userID, budgetID string, input BudgetWriteInput) (result Row, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		current, err := loadBudgetWriteRow(ctx, tx, budgetID, userID)
		if err != nil {
			return err
		}
		input = mergeBudgetWrite(current, input)
		if err := validateBudgetWrite(input, false); err != nil {
			return err
		}
		if err := validateBudgetRelations(ctx, tx, userID, input); err != nil {
			return err
		}
		if err := rejectBudgetOverlap(ctx, tx, userID, input, budgetID); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, updateBudgetWriteSQL, budgetID, userID, input.WalletID, input.Period, input.Amount,
			input.Currency, input.ThresholdWarning, input.ThresholdCritical, input.StartDate, input.Scope, input.CategoryID).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBudgetNotFound
			}
			return fmt.Errorf("update budget: %w", err)
		}
		result, err = loadBudgetWriteRow(ctx, tx, id, userID)
		return err
	})
	return result, err
}

func (repository *postgresWriteRepository) DeleteBudget(ctx context.Context, userID, budgetID string) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, deleteBudgetWriteSQL, budgetID, userID)
		if err != nil {
			return fmt.Errorf("delete budget: %w", err)
		}
		if result.RowsAffected() == 0 {
			return ErrBudgetNotFound
		}
		return nil
	})
}

func (repository *postgresWriteRepository) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	result := "SUCCESS"
	if status >= 400 {
		result = "FAILURE"
	}
	if _, err := repository.database.Exec(ctx, writeAuditSQL, userID, method, path, status, result); err != nil {
		return fmt.Errorf("write budget audit record: %w", err)
	}
	return nil
}
