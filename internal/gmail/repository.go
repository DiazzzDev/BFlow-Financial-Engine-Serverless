package gmail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type gmailDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct{ database gmailDatabase }

// NewRepository creates PostgreSQL persistence for Gmail OAuth and import state.
func NewRepository(database gmailDatabase) Repository { return &postgresRepository{database: database} }

func (repository *postgresRepository) Status(ctx context.Context, userID string) (Status, error) {
	var status string
	err := repository.database.QueryRow(ctx, `SELECT status FROM gmail_integrations WHERE user_id=$1::uuid`, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{Connected: false, Status: "DISCONNECTED"}, nil
	}
	if err != nil {
		return Status{}, fmt.Errorf("load gmail status: %w", err)
	}
	connected := status == "CONNECTED"
	if !connected {
		status = "REVOKED"
	}
	return Status{Connected: connected, Status: status}, nil
}

func (repository *postgresRepository) Integration(ctx context.Context, userID, integrationID string) (Integration, bool, error) {
	query := `SELECT id::text,user_id::text,wallet_id::text,encrypted_refresh_token,status FROM gmail_integrations WHERE user_id=$1::uuid`
	args := []any{userID}
	if integrationID != "" {
		query += ` AND id=$2::uuid`
		args = append(args, integrationID)
	}
	var item Integration
	var walletID pgtype.Text
	err := repository.database.QueryRow(ctx, query, args...).Scan(&item.ID, &item.UserID, &walletID, &item.EncryptedRefreshToken, &item.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Integration{}, false, nil
	}
	if err != nil {
		return Integration{}, false, fmt.Errorf("load gmail integration: %w", err)
	}
	if walletID.Valid {
		item.WalletID = &walletID.String
	}
	return item, true, nil
}

func (repository *postgresRepository) DeleteIntegration(ctx context.Context, userID string) error {
	if _, err := repository.database.Exec(ctx, `DELETE FROM gmail_integrations WHERE user_id=$1::uuid`, userID); err != nil {
		return fmt.Errorf("delete gmail integration: %w", err)
	}
	return nil
}

func (repository *postgresRepository) Imports(ctx context.Context, userID string) ([]Import, error) {
	rows, err := repository.database.Query(ctx, `
		SELECT id::text,status,transaction_id::text,expense_id::text,transaction_type,error_code,created_at
		FROM gmail_imports WHERE user_id=$1::uuid ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, fmt.Errorf("query gmail imports: %w", err)
	}
	defer rows.Close()
	items := make([]Import, 0)
	for rows.Next() {
		var item Import
		var transactionID, expenseID, transactionType, errorCode pgtype.Text
		if err := rows.Scan(&item.ID, &item.Status, &transactionID, &expenseID, &transactionType, &errorCode, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan gmail import: %w", err)
		}
		item.TransactionID = optionalText(transactionID)
		item.ExpenseID = optionalText(expenseID)
		item.TransactionType = optionalText(transactionType)
		item.ErrorCode = optionalText(errorCode)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate gmail imports: %w", err)
	}
	return items, nil
}

func (repository *postgresRepository) RequireWallet(ctx context.Context, userID, walletID string) error {
	var exists bool
	err := repository.database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE user_id=$1::uuid AND wallet_id=$2::uuid)`, userID, walletID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check gmail wallet access: %w", err)
	}
	if !exists {
		return httpx.ErrWalletAccessDenied
	}
	return nil
}

func (repository *postgresRepository) SetIntegrationWallet(ctx context.Context, integrationID, walletID string) error {
	if _, err := repository.database.Exec(ctx, `UPDATE gmail_integrations SET wallet_id=$2::uuid,updated_at=now() WHERE id=$1::uuid`, integrationID, walletID); err != nil {
		return fmt.Errorf("save Gmail auto-sync wallet: %w", err)
	}
	return nil
}

func (repository *postgresRepository) ResolveUser(ctx context.Context, subject string) (string, error) {
	return authz.ResolveUserID(ctx, repository.database, subject, authz.ReadOperation("gmail"))
}

func (repository *postgresRepository) CreateOAuthState(ctx context.Context, hash, userID string, expiresAt time.Time) error {
	if _, err := repository.database.Exec(ctx, `INSERT INTO gmail_oauth_states(state_hash,user_id,expires_at) VALUES($1,$2::uuid,$3)`, hash, userID, expiresAt); err != nil {
		return fmt.Errorf("insert gmail OAuth state: %w", err)
	}
	return nil
}

func (repository *postgresRepository) ConsumeOAuthState(ctx context.Context, hash string, now time.Time) (User, bool, error) {
	var userID string
	err := repository.database.QueryRow(ctx, `
		UPDATE gmail_oauth_states SET consumed_at=$2
		WHERE state_hash=$1 AND consumed_at IS NULL AND expires_at>$2
		RETURNING user_id::text`, hash, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("consume gmail OAuth state: %w", err)
	}
	user, err := repository.loadUser(ctx, userID)
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

func (repository *postgresRepository) DefaultWallet(ctx context.Context, userID string) (string, bool, error) {
	var walletID string
	err := repository.database.QueryRow(ctx, `
		SELECT wallet_id::text FROM wallet_users WHERE user_id=$1::uuid
		ORDER BY is_default DESC,created_at ASC LIMIT 1`, userID).Scan(&walletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("load default gmail wallet: %w", err)
	}
	return walletID, true, nil
}

func (repository *postgresRepository) UpsertIntegration(ctx context.Context, userID, encryptedToken string, walletID *string) error {
	_, err := repository.database.Exec(ctx, `
		INSERT INTO gmail_integrations(user_id,encrypted_refresh_token,status,wallet_id)
		VALUES($1::uuid,$2,'CONNECTED',$3::uuid)
		ON CONFLICT(user_id) DO UPDATE SET encrypted_refresh_token=EXCLUDED.encrypted_refresh_token,
		status='CONNECTED',wallet_id=COALESCE(EXCLUDED.wallet_id,gmail_integrations.wallet_id),updated_at=now()`, userID, encryptedToken, walletID)
	if err != nil {
		return fmt.Errorf("upsert gmail integration: %w", err)
	}
	return nil
}

func (repository *postgresRepository) UpdateIntegrationStatus(ctx context.Context, integrationID, status string) error {
	if _, err := repository.database.Exec(ctx, `UPDATE gmail_integrations SET status=$2,updated_at=now() WHERE id=$1::uuid`, integrationID, status); err != nil {
		return fmt.Errorf("update gmail integration status: %w", err)
	}
	return nil
}
