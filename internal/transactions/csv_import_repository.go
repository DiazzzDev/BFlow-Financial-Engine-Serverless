package transactions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type postgresCSVImportRepository struct{ database writeDatabase }

// NewCSVImportRepository creates the PostgreSQL lookup adapter for CSV imports.
func NewCSVImportRepository(database writeDatabase) CSVImportRepository {
	return &postgresCSVImportRepository{database: database}
}

func (repository *postgresCSVImportRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	return (&postgresWriteRepository{database: repository.database}).ResolveActiveUser(ctx, subject)
}

func (repository *postgresCSVImportRepository) WalletAccessible(ctx context.Context, walletID, userID string) (bool, error) {
	var allowed bool
	if err := repository.database.QueryRow(ctx, membershipSQL, walletID, userID).Scan(&allowed); err != nil {
		return false, fmt.Errorf("query CSV import wallet membership: %w", err)
	}
	return allowed, nil
}

func (repository *postgresCSVImportRepository) ResolveCategory(ctx context.Context, name string) (resolvedCSVCategory, bool, error) {
	var category resolvedCSVCategory
	err := repository.database.QueryRow(ctx, `SELECT id::text,type::text FROM categories WHERE lower(name)=lower($1) LIMIT 1`, name).Scan(&category.id, &category.typeName)
	if errors.Is(err, pgx.ErrNoRows) {
		return resolvedCSVCategory{}, false, nil
	}
	if err != nil {
		return resolvedCSVCategory{}, false, fmt.Errorf("resolve imported transaction category: %w", err)
	}
	return category, true, nil
}
