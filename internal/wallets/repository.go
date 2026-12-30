package wallets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const walletFilterSQL = `
	FROM wallet_users wu
	JOIN wallets w ON w.id = wu.wallet_id
	WHERE wu.user_id = $1::uuid
	  AND ($2 = '' OR upper(w.name) LIKE $3)
	  AND ($4::text IS NULL OR wu.role::text = $4)
	  AND ($5::text IS NULL
	       OR ($5 = 'MINE' AND (
	            SELECT count(*) FROM wallet_users scoped
	            WHERE scoped.wallet_id = wu.wallet_id
	       ) = 1)
	       OR ($5 = 'SHARED' AND (
	            SELECT count(*) FROM wallet_users scoped
	            WHERE scoped.wallet_id = wu.wallet_id
	       ) > 1))
`

const countWalletsSQL = "SELECT count(*) " + walletFilterSQL

const listWalletsSQL = `
	SELECT w.id::text, w.name, w.description, w.currency::text,
	       w.balance::text, w.initial_value::text, w.created_at,
	       w.updated_at, wu.role::text, wu.is_default,
	       (SELECT count(*)::int FROM wallet_users members
	        WHERE members.wallet_id = wu.wallet_id)
` + walletFilterSQL + "%s LIMIT $6 OFFSET $7"

const walletDetailSQL = `
	SELECT w.id::text, w.name, w.description, w.currency::text,
	       w.balance::text, w.initial_value::text, w.created_at,
	       w.updated_at, wu.role::text, wu.is_default,
	       (SELECT count(*)::int FROM wallet_users members
	        WHERE members.wallet_id = w.id)
	FROM wallets w
	JOIN wallet_users wu ON wu.wallet_id = w.id
	WHERE w.id = $1::uuid AND wu.user_id = $2::uuid
`

const walletMembersSQL = `
	SELECT u.id::text, u.email, u.name, u.picture_url,
	       wu.role::text, wu.created_at
	FROM wallet_users wu
	JOIN users u ON u.id = wu.user_id
	WHERE wu.wallet_id = $1::uuid
	  AND EXISTS (
	      SELECT 1 FROM wallet_users access
	      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
	  )
`

type postgresRepository struct {
	database pg.Queryer
}

// NewRepository constructs a new Repository.
func NewRepository(database pg.Queryer) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) ListWallets(ctx context.Context, userID string, filter Filter, page paging.Request) (Page[Wallet], error) {
	total, err := repository.countWallets(ctx, userID, filter)
	if err != nil {
		return Page[Wallet]{}, err
	}
	order, err := paging.SQLOrder(page.Sort, walletSortColumns())
	if err != nil {
		return Page[Wallet]{}, &invalidSortError{cause: err}
	}
	items, err := repository.fetchWallets(ctx, userID, filter, page, order)
	if err != nil {
		return Page[Wallet]{}, err
	}
	return Page[Wallet]{Items: items, Total: total}, nil
}

func (repository *postgresRepository) countWallets(ctx context.Context, userID string, filter Filter) (int64, error) {
	var total int64
	err := repository.database.QueryRow(ctx, countWalletsSQL, userID, filter.Query, walletPattern(filter.Query), filter.Role, filter.Scope).Scan(&total)
	if err != nil {
		return 0, &repositoryError{operation: "count user wallets", cause: err}
	}
	return total, nil
}

func (repository *postgresRepository) fetchWallets(ctx context.Context, userID string, filter Filter, page paging.Request, order string) ([]Wallet, error) {
	rows, err := repository.database.Query(
		ctx, fmt.Sprintf(listWalletsSQL, order),
		userID, filter.Query, walletPattern(filter.Query), filter.Role, filter.Scope,
		page.Size, page.Number*page.Size,
	)
	if err != nil {
		return nil, &repositoryError{operation: "query user wallets", cause: err}
	}
	defer rows.Close()
	return scanWalletRows(rows)
}

func scanWalletRows(rows pgx.Rows) ([]Wallet, error) {
	items := make([]Wallet, 0)
	for rows.Next() {
		var item Wallet
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Currency,
			&item.Balance, &item.InitialValue, &item.CreatedAt, &updatedAt,
			&item.Role, &item.Default, &item.MemberCount); err != nil {
			return nil, &repositoryError{operation: "scan wallet", cause: err}
		}
		if updatedAt.Valid {
			value := timex.InstantTime(updatedAt.Time)
			item.UpdatedAt = &value
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate wallets", cause: err}
	}
	return items, nil
}

func walletSortColumns() map[string]string {
	return map[string]string{
		"id": "w.id", "name": "w.name", "description": "w.description",
		"currency": "w.currency", "balance": "w.balance",
		"initialvalue": "w.initial_value", "createdat": "w.created_at",
		"updatedat": "w.updated_at", "role": "wu.role",
		"defaultwallet": "wu.is_default",
		"membercount":   "(SELECT count(*) FROM wallet_users sort_members WHERE sort_members.wallet_id = wu.wallet_id)",
	}
}

func walletPattern(query string) string {
	return "%" + strings.ToUpper(query) + "%"
}

func (repository *postgresRepository) WalletDetail(ctx context.Context, userID, walletID string) (Wallet, error) {
	var item Wallet
	var updatedAt pgtype.Timestamptz
	err := repository.database.QueryRow(ctx, walletDetailSQL, walletID, userID).Scan(
		&item.ID, &item.Name, &item.Description, &item.Currency, &item.Balance,
		&item.InitialValue, &item.CreatedAt, &updatedAt, &item.Role, &item.Default, &item.MemberCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Wallet{}, ErrWalletNotAccessible
	}
	if err != nil {
		return Wallet{}, &repositoryError{operation: "load authorized wallet", cause: err}
	}
	if updatedAt.Valid {
		value := timex.InstantTime(updatedAt.Time)
		item.UpdatedAt = &value
	}
	return item, nil
}

func (repository *postgresRepository) WalletMembers(ctx context.Context, userID, walletID string) ([]Member, error) {
	rows, err := repository.database.Query(ctx, walletMembersSQL, walletID, userID)
	if err != nil {
		return nil, &repositoryError{operation: "query wallet members", cause: err}
	}
	defer rows.Close()
	return scanMembers(rows)
}

func scanMembers(rows pgx.Rows) ([]Member, error) {
	items := make([]Member, 0)
	for rows.Next() {
		var item Member
		var name, pictureURL pgtype.Text
		if err := rows.Scan(&item.ID, &item.Email, &name, &pictureURL, &item.Role, &item.JoinedAt); err != nil {
			return nil, &repositoryError{operation: "scan wallet member", cause: err}
		}
		if name.Valid {
			item.Name = &name.String
		}
		if pictureURL.Valid {
			item.PictureURL = &pictureURL.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, &repositoryError{operation: "iterate wallet members", cause: err}
	}
	return items, nil
}
