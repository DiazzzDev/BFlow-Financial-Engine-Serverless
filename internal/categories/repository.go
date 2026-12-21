package categories

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5/pgtype"
)

const listCategoriesSQL = `
	SELECT id::text, name, type, icon, color
	FROM categories
`

type postgresRepository struct {
	database pg.Queryer
}

func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := repository.database.Query(ctx, listCategoriesSQL)
	if err != nil {
		return nil, &repositoryError{operation: "query categories", cause: err}
	}
	defer rows.Close()

	categories := make([]Category, 0)
	for rows.Next() {
		var category Category
		var icon, color pgtype.Text
		if err := rows.Scan(&category.ID, &category.Name, &category.Type, &icon, &color); err != nil {
			return nil, &repositoryError{operation: "scan category", cause: err}
		}
		if icon.Valid {
			category.Icon = &icon.String
		}
		if color.Valid {
			category.Color = &color.String
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate categories", cause: err}
	}
	return categories, nil
}
