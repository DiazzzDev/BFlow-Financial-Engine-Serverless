package dashboard

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
)

// Repository is the public type used by this package.
type Repository interface {
	BalanceTotals(context.Context, string, *string, MonthRange) (BalanceTotals, error)
	AverageTotals(context.Context, string, AverageRanges) (AverageTotals, error)
	RecentActivity(context.Context, string, RecentFilter) ([]RecentActivity, error)
	BudgetHealthRows(context.Context, string) ([]BudgetRow, error)
}

type postgresRepository struct {
	database pg.Queryer
}

// NewRepository constructs a new Repository.
func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}
