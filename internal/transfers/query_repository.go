package transfers

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type queryRepository struct{ database pg.Queryer }

// NewReadRepository creates the PostgreSQL transfer history repository.
func NewReadRepository(database pg.Queryer) ReadRepository {
	return &queryRepository{database: database}
}

func (repository *queryRepository) List(ctx context.Context, userID, walletID string, page paging.Request) (TransferPage, error) {
	order, err := paging.SQLOrder(page.Sort, transferSortColumns)
	if err != nil {
		return TransferPage{}, err
	}
	query := transferPageQuery(userID, walletID, order, page)
	var total int64
	if err := repository.database.QueryRow(ctx, query.countSQL, query.countArgs...).Scan(&total); err != nil {
		return TransferPage{}, fmt.Errorf("count transfers: %w", err)
	}
	rows, err := repository.database.Query(ctx, query.pageSQL, query.pageArgs...)
	if err != nil {
		return TransferPage{}, fmt.Errorf("query transfers: %w", err)
	}
	defer rows.Close()
	items, err := transferRows(rows)
	if err != nil {
		return TransferPage{}, err
	}
	return TransferPage{Items: items, Total: total}, nil
}

func transferRows(rows pgx.Rows) ([]TransferResponse, error) {
	items := make([]TransferResponse, 0)
	for rows.Next() {
		item, err := scanTransfer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transfer: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transfers: %w", err)
	}
	return items, nil
}

func scanTransfer(rows pgx.Rows) (TransferResponse, error) {
	var item TransferResponse
	var amount string
	var description pgtype.Text
	err := rows.Scan(&item.ID, &item.FromWalletID, &item.FromWalletName,
		&item.ToWalletID, &item.ToWalletName, &amount, &description, &item.Status)
	if err != nil {
		return TransferResponse{}, err
	}
	item.Amount = money.Decimal(amount)
	if description.Valid {
		item.Description = &description.String
	}
	return item, nil
}
