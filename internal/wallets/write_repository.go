package wallets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type writeDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresWriteRepository struct {
	database writeDatabase
	beginner pg.Beginner
}

// NewWriteRepository constructs a new WriteRepository.
func NewWriteRepository(database writeDatabase, beginner pg.Beginner) WalletWriteRepository {
	return &postgresWriteRepository{database: database, beginner: beginner}
}

func (repository *postgresWriteRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, `SELECT id::text,status FROM users WHERE cognito_sub=$1`, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve wallet write user: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresWriteRepository) Create(ctx context.Context, userID string, input WalletCreateInput) (wallet Wallet, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		if err := enforceWalletPlanLimit(ctx, tx, userID); err != nil {
			return err
		}
		var id string
		description := ""
		if input.Description != nil {
			description = strings.TrimSpace(*input.Description)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO wallets (id,name,description,currency,balance,initial_value,created_at,updated_at,version)
			VALUES (gen_random_uuid(),$1,$2,$3,$4::numeric,$4::numeric,now(),now(),0) RETURNING id::text`,
			strings.TrimSpace(input.Name), description, input.Currency, input.InitialValue).Scan(&id); err != nil {
			return fmt.Errorf("insert wallet: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_users (id,wallet_id,user_id,role,created_at,is_default)
			VALUES (gen_random_uuid(),$1::uuid,$2::uuid,'OWNER',now(),false)`, id, userID); err != nil {
			return fmt.Errorf("insert wallet owner: %w", err)
		}
		wallet, err = readWrittenWallet(ctx, tx, userID, id)
		return err
	})
	return wallet, err
}

func (repository *postgresWriteRepository) Update(ctx context.Context, userID, walletID string, input WalletUpdateInput) (wallet Wallet, err error) {
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		role, err := walletRole(ctx, tx, walletID, userID)
		if err != nil {
			return err
		}
		if role != "OWNER" {
			return ErrWalletOwnerOnly
		}
		command, err := tx.Exec(ctx, `UPDATE wallets SET name=$3,description=$4,updated_at=now(),version=version+1 WHERE id=$1::uuid AND EXISTS (SELECT 1 FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid)`, walletID, userID, strings.TrimSpace(input.Name), input.Description)
		if err != nil {
			return fmt.Errorf("update wallet: %w", err)
		}
		if command.RowsAffected() == 0 {
			return ErrWalletNotAccessible
		}
		wallet, err = readWrittenWallet(ctx, tx, userID, walletID)
		return err
	})
	return wallet, err
}

func (repository *postgresWriteRepository) Delete(ctx context.Context, userID, walletID string) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		role, err := walletRole(ctx, tx, walletID, userID)
		if err != nil {
			return err
		}
		if role != "OWNER" {
			return httpx.NewAPIError(403, "FORBIDDEN", "Only owners can delete the wallet.", nil)
		}
		var history bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM expenses WHERE wallet_id=$1::uuid)
			OR EXISTS(SELECT 1 FROM incomes WHERE wallet_id=$1::uuid)
			OR EXISTS(SELECT 1 FROM transfer WHERE from_wallet_id=$1::uuid OR to_wallet_id=$1::uuid)
			OR EXISTS(SELECT 1 FROM recurring_transactions WHERE wallet_id=$1::uuid)`, walletID).Scan(&history); err != nil {
			return fmt.Errorf("check wallet history: %w", err)
		}
		if history {
			return httpx.NewAPIError(409, "CONFLICT", "Wallet cannot be permanently deleted because it has financial history. Archive the wallet instead.", nil)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM wallet_users WHERE wallet_id=$1::uuid`, walletID); err != nil {
			return fmt.Errorf("delete wallet members: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM wallets WHERE id=$1::uuid`, walletID); err != nil {
			return fmt.Errorf("delete wallet: %w", err)
		}
		return nil
	})
}

func readWrittenWallet(ctx context.Context, query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID, walletID string) (Wallet, error) {
	var result Wallet
	var created, updated time.Time
	err := query.QueryRow(ctx, `
		SELECT w.id::text,w.name,w.description,w.currency,w.balance::text,w.initial_value::text,
		 w.created_at,w.updated_at,wu.role::text,wu.is_default,
		 (SELECT count(*)::int FROM wallet_users n WHERE n.wallet_id=w.id)
		FROM wallets w JOIN wallet_users wu ON wu.wallet_id=w.id
		WHERE w.id=$1::uuid AND wu.user_id=$2::uuid`, walletID, userID).Scan(
		&result.ID, &result.Name, &result.Description, &result.Currency, &result.Balance, &result.InitialValue,
		&created, &updated, &result.Role, &result.Default, &result.MemberCount)
	if err != nil {
		return Wallet{}, fmt.Errorf("load written wallet: %w", err)
	}
	result.CreatedAt = timex.InstantTime(created)
	updatedValue := timex.InstantTime(updated)
	result.UpdatedAt = &updatedValue
	return result, nil
}

func walletRole(ctx context.Context, query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, walletID, userID string) (string, error) {
	var role string
	err := query.QueryRow(ctx, `SELECT role::text FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid`, walletID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: %w", httpx.ErrWalletDenied, authz.ErrWalletMembership)
	}
	if err != nil {
		return "", fmt.Errorf("query wallet role: %w", err)
	}
	return role, nil
}

const walletPlanFeatureSQL = `
	SELECT pf.enabled, pf."limit", f.name
	FROM subscriptions s
	JOIN plan_features pf ON pf.plan_id=s.plan_id
	JOIN features f ON f.id=pf.feature_id
	WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE') AND f.code='WALLETS'
	ORDER BY CASE s.status WHEN 'ACTIVE' THEN 0 ELSE 1 END LIMIT 1`

func enforceWalletPlanLimit(ctx context.Context, tx pgx.Tx, userID string) error {
	var enabled bool
	var limit pgtype.Int4
	var name string
	err := tx.QueryRow(ctx, walletPlanFeatureSQL, userID).Scan(&enabled, &limit, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Usuario sin suscripción activa.", err)
	}
	if err != nil {
		return fmt.Errorf("resolve wallet plan feature: %w", err)
	}
	if !enabled {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Tu plan no incluye "+name+".", nil)
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM wallet_users WHERE user_id=$1::uuid AND role='OWNER'`, userID).Scan(&count); err != nil {
		return fmt.Errorf("count owned wallets for plan: %w", err)
	}
	if limit.Valid && count >= int64(limit.Int32) {
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", fmt.Sprintf("Alcanzaste el límite de %d %s.", limit.Int32, name), nil)
	}
	return nil
}
