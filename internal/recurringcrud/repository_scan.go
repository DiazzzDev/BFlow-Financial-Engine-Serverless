package recurringcrud

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func queryResponses(ctx context.Context, queryer pg.Queryer, query, key string) ([]response, error) {
	rows, err := queryer.Query(ctx, query, key)
	if err != nil {
		return nil, fmt.Errorf("list recurring transactions: %w", err)
	}
	defer rows.Close()
	items := make([]response, 0)
	for rows.Next() {
		item, err := scanResponse(rows)
		if err != nil {
			return nil, fmt.Errorf("scan recurring transaction: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read recurring transactions: %w", err)
	}
	return items, nil
}

func loadRecurring(ctx context.Context, queryer pg.QueryRower, id string) (storedRecurring, error) {
	item, err := scanStored(queryer.QueryRow(ctx, recurringByIDSQL, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return storedRecurring{}, ErrNotFound
	}
	if err != nil {
		return storedRecurring{}, fmt.Errorf("load recurring transaction: %w", err)
	}
	return item, nil
}

func loadResponse(ctx context.Context, queryer pg.QueryRower, id string) (response, error) {
	item, err := scanResponse(queryer.QueryRow(ctx, recurringResponseByIDSQL, id))
	if err != nil {
		return response{}, fmt.Errorf("load recurring response: %w", err)
	}
	return item, nil
}

func scanResponse(row pgx.Row) (response, error) {
	item, err := scanStored(row)
	return item.response, err
}

func scanStored(row pgx.Row) (storedRecurring, error) {
	var item storedRecurring
	var endDate, categoryID pgtype.Text
	err := row.Scan(&item.ID, &item.Title, &item.Amount, &item.Type, &item.Frequency, &item.IntervalValue,
		&item.StartDate, &endDate, &item.NextExecutionDate, &item.Active, &item.WalletID, &categoryID, &item.UserID)
	if err != nil {
		return storedRecurring{}, err
	}
	item.EndDate, item.CategoryID = textPointer(endDate), textPointer(categoryID)
	return item, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
