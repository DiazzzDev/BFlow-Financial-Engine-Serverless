package plans

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const activePlansSQL = `SELECT id::text,code,name,price::text,billing_period::text
FROM plans WHERE active=true ORDER BY price::numeric ASC`

const activePlanSQL = `SELECT id::text,code,name,price::text,billing_period::text
FROM plans WHERE active=true AND id=$1::uuid`

const planBenefitsSQL = `SELECT f.code,f.name,f.limitable,pf."limit",pf.enabled
FROM plan_features pf JOIN features f ON f.id=pf.feature_id
WHERE pf.plan_id=$1::uuid ORDER BY f.code ASC`

// Repository reads active plans and their feature benefits.
type Repository interface {
	ListActive(context.Context) ([]Plan, error)
	FindActive(context.Context, string) (Plan, error)
	ListBenefits(context.Context, string) ([]Benefit, error)
}

type postgresRepository struct{ database pg.Queryer }

// NewRepository creates a PostgreSQL-backed plan repository.
func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) ListActive(ctx context.Context) ([]Plan, error) {
	rows, err := repository.database.Query(ctx, activePlansSQL)
	if err != nil {
		return nil, fmt.Errorf("query active plans: %w", err)
	}
	defer rows.Close()
	plans := make([]Plan, 0)
	for rows.Next() {
		plan, scanErr := scanPlan(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan active plan: %w", scanErr)
		}
		plans = append(plans, plan)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active plans: %w", err)
	}
	return plans, nil
}

func (repository *postgresRepository) FindActive(ctx context.Context, id string) (Plan, error) {
	plan, err := scanPlan(repository.database.QueryRow(ctx, activePlanSQL, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, ErrNotFound
	}
	if err != nil {
		return Plan{}, fmt.Errorf("query active plan: %w", err)
	}
	return plan, nil
}

func (repository *postgresRepository) ListBenefits(ctx context.Context, planID string) ([]Benefit, error) {
	rows, err := repository.database.Query(ctx, planBenefitsSQL, planID)
	if err != nil {
		return nil, fmt.Errorf("query plan benefits: %w", err)
	}
	defer rows.Close()
	benefits := make([]Benefit, 0)
	for rows.Next() {
		var item Benefit
		var limit pgtype.Int4
		if err := rows.Scan(&item.Code, &item.Name, &item.Limitable, &limit, &item.Enabled); err != nil {
			return nil, fmt.Errorf("scan plan benefit: %w", err)
		}
		if limit.Valid {
			value := int(limit.Int32)
			item.Limit = &value
		}
		benefits = append(benefits, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate plan benefits: %w", err)
	}
	return benefits, nil
}

type rowScanner interface{ Scan(...any) error }

func scanPlan(row rowScanner) (Plan, error) {
	var plan Plan
	err := row.Scan(&plan.ID, &plan.Code, &plan.Name, &plan.Price, &plan.BillingPeriod)
	return plan, err
}
