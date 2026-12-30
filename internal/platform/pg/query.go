package pg

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// QueryRower executes a query expected to return at most one row.
type QueryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Queryer executes queries that return rows.
type Queryer interface {
	QueryRower
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// Beginner starts a PostgreSQL transaction.
type Beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}
