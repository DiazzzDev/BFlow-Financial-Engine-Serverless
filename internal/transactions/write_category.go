package transactions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func validateCategory(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, categoryID *string, kind, language string) error {
	if categoryID == nil {
		return nil
	}
	var id, name, actual string
	var icon, color pgtype.Text
	err := queryer.QueryRow(ctx, categorySQL, *categoryID).Scan(&id, &name, &actual, &icon, &color)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCategoryNotFound
	}
	if err != nil {
		return fmt.Errorf("resolve transaction category: %w", err)
	}
	want := "INCOME"
	if kind == "expense" {
		want = "EXPENSE"
	}
	if actual != want {
		return categoryTypeError{actual: actual, kind: kind, language: language}
	}
	return nil
}
