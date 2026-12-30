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

const createCategorySQL = `
	INSERT INTO categories (id, name, type, system_defined, icon, color, created_at)
	VALUES (gen_random_uuid(), $1, $2, false, $3, $4, now())
	RETURNING id::text, name, type, icon, color
`

type postgresRepository struct {
	database pg.Queryer
}

// NewRepository constructs a new Repository.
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
		var categoryType, icon, color pgtype.Text
		if err := rows.Scan(&category.ID, &category.Name, &categoryType, &icon, &color); err != nil {
			return nil, &repositoryError{operation: "scan category", cause: err}
		}
		category.Type = nullableString(categoryType)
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

func (repository *postgresRepository) CreateCategory(ctx context.Context, input CreateCategory) (Category, error) {
	var category Category
	var categoryType, icon, color pgtype.Text
	if err := repository.database.QueryRow(ctx, createCategorySQL, input.Name, input.Type, input.Icon, input.Color).
		Scan(&category.ID, &category.Name, &categoryType, &icon, &color); err != nil {
		return Category{}, &repositoryError{operation: "create category", cause: err}
	}
	category.Type, category.Icon, category.Color = nullableString(categoryType), nullableString(icon), nullableString(color)
	return category, nil
}

func nullableString(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
