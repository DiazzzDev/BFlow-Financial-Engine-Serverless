package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Repository is the public type used by this package.
type Repository interface {
	List(context.Context, ListRequest) (Page, error)
}

type postgresRepository struct {
	database pg.Queryer
}

// NewRepository constructs a new Repository.
func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) List(ctx context.Context, request ListRequest) (Page, error) {
	query := buildQuery(request)
	var total int64
	if err := repository.database.QueryRow(ctx, query.countSQL, query.countArgs...).Scan(&total); err != nil {
		return Page{}, &repositoryError{operation: "count transaction history", cause: err}
	}
	items, err := repository.fetch(ctx, query)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: items, Total: total}, nil
}

func (repository *postgresRepository) fetch(ctx context.Context, query builtQuery) ([]Transaction, error) {
	rows, err := repository.database.Query(ctx, query.pageSQL, query.pageArgs...)
	if err != nil {
		return nil, &repositoryError{operation: "query transaction history", cause: err}
	}
	defer rows.Close()
	return mapRows(rows)
}

func mapRows(rows pgx.Rows) ([]Transaction, error) {
	items := make([]Transaction, 0)
	for rows.Next() {
		item, err := mapRow(rows)
		if err != nil {
			return nil, &repositoryError{operation: "scan transaction history row", cause: err}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate transaction history", cause: err}
	}
	return items, nil
}

func mapRow(rows pgx.Rows) (Transaction, error) {
	var item Transaction
	var description, counterpartID, counterpartName pgtype.Text
	var categoryID, categoryName, categoryIcon, categoryColor pgtype.Text
	var contributorName, contributorEmail, contributorPicture pgtype.Text
	var status, source pgtype.Text
	var memberCount int64
	err := rows.Scan(
		&item.ID, &item.Type, &item.Title, &description, &item.Amount, &item.Date,
		&item.WalletID, &item.WalletName, &counterpartID, &counterpartName,
		&categoryID, &categoryName, &categoryIcon, &categoryColor,
		&item.ContributorID, &contributorName, &contributorEmail, &contributorPicture,
		&memberCount, &status, &source,
	)
	if err != nil {
		return Transaction{}, fmt.Errorf("scan transaction columns: %w", err)
	}
	item.Description = textPointer(description)
	item.CounterpartWalletID = textPointer(counterpartID)
	item.CounterpartWalletName = textPointer(counterpartName)
	item.CategoryID = textPointer(categoryID)
	item.CategoryName = textPointer(categoryName)
	item.CategoryIcon = textPointer(categoryIcon)
	item.CategoryColor = textPointer(categoryColor)
	item.Status = textPointer(status)
	item.Source = textPointer(source)
	if memberCount > 1 {
		item.ContributorName = textPointer(contributorName)
		item.ContributorEmail = textPointer(contributorEmail)
		item.ContributorPictureURL = textPointer(contributorPicture)
	}
	return item, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
