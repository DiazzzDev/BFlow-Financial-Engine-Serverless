package pg

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type QueryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Queryer interface {
	QueryRower
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type Beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}
