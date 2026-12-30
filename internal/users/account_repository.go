package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/jackc/pgx/v5"
)

// PictureMetadata returns the storage metadata for an account's profile picture.
func (repository *PostgresRepository) PictureMetadata(ctx context.Context, userID string) (PictureMetadata, error) {
	var source string
	err := repository.db.QueryRow(ctx, `SELECT picture_source FROM users WHERE id=$1::uuid`, userID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return PictureMetadata{}, ErrUserNotFound
	}
	if err != nil {
		return PictureMetadata{}, fmt.Errorf("load profile picture metadata: %w", err)
	}
	if source != "S3" {
		return PictureMetadata{}, ErrPictureNotFound
	}
	return PictureMetadata{ContentType: ""}, nil
}

// UpdatePicture saves the profile picture URL for an active account.
func (repository *PostgresRepository) UpdatePicture(ctx context.Context, subject, pictureURL string) error {
	result, err := repository.db.Exec(ctx, `UPDATE users SET picture_url=$2,picture_source='S3',updated_at=now() WHERE cognito_sub=$1 AND status='ACTIVE'`, subject, pictureURL)
	if err != nil {
		return fmt.Errorf("save profile picture URL: %w", err)
	}
	if result.RowsAffected() == 0 {
		_, err = repository.Profile(ctx, subject, true)
		return err
	}
	return nil
}

// RequestDeletion marks an active account for deletion after its grace period.
func (repository *PostgresRepository) RequestDeletion(ctx context.Context, subject string, requestedAt time.Time) (DeletionUser, error) {
	user, err := scanLifecycleUser(repository.db.QueryRow(ctx, requestDeletionSQL, subject, requestedAt))
	if errors.Is(err, pgx.ErrNoRows) {
		return lifecycleUserForFailedUpdate(ctx, repository, subject, ErrAccountNotActive)
	}
	return user, err
}

// CancelDeletion restores an account whose deletion is still pending.
func (repository *PostgresRepository) CancelDeletion(ctx context.Context, subject string) (DeletionUser, error) {
	user, err := scanLifecycleUser(repository.db.QueryRow(ctx, cancelDeletionSQL, subject))
	if errors.Is(err, pgx.ErrNoRows) {
		return lifecycleUserForFailedUpdate(ctx, repository, subject, ErrDeletionNotPending)
	}
	return user, err
}

const requestDeletionSQL = `UPDATE users SET status='PENDING_DELETION',deletion_requested_at=$2,updated_at=now()
WHERE cognito_sub=$1 AND status='ACTIVE' RETURNING id::text,email,COALESCE(name,''),language,status,COALESCE(cognito_sub,''),deletion_requested_at`
const cancelDeletionSQL = `UPDATE users SET status='ACTIVE',deletion_requested_at=NULL,updated_at=now()
WHERE cognito_sub=$1 AND status='PENDING_DELETION' RETURNING id::text,email,COALESCE(name,''),language,status,COALESCE(cognito_sub,''),deletion_requested_at`

type lifecycleScanner interface{ Scan(...any) error }

func scanLifecycleUser(row lifecycleScanner) (DeletionUser, error) {
	var user DeletionUser
	err := row.Scan(&user.ID, &user.Email, &user.Name, &user.Language, &user.Status, &user.CognitoSubject, &user.DeletionRequestedAt)
	return user, err
}

func lifecycleUserForFailedUpdate(ctx context.Context, repository *PostgresRepository, subject string, stateErr error) (DeletionUser, error) {
	user, err := scanLifecycleUser(repository.db.QueryRow(ctx, lifecycleUserSQL, subject))
	if errors.Is(err, pgx.ErrNoRows) {
		return DeletionUser{}, ErrUserNotFound
	}
	if err != nil {
		return DeletionUser{}, fmt.Errorf("load account deletion state: %w", err)
	}
	return user, stateErr
}

const lifecycleUserSQL = `SELECT id::text,email,COALESCE(name,''),language,status,COALESCE(cognito_sub,''),deletion_requested_at FROM users WHERE cognito_sub=$1`

// ExportUserData collects the profile, wallets, expenses, and incomes for one account.
func (repository *PostgresRepository) ExportUserData(ctx context.Context, subject string) (UserDataExport, error) {
	result, err := loadExportProfile(ctx, repository.db, subject)
	if err != nil {
		return UserDataExport{}, err
	}
	result.Wallets, err = loadExportWallets(ctx, repository, result.Profile.ID)
	if err != nil {
		return UserDataExport{}, err
	}
	result.Expenses, err = loadExportTransactions(ctx, repository, result.Profile.ID, "expenses")
	if err != nil {
		return UserDataExport{}, err
	}
	result.Incomes, err = loadExportTransactions(ctx, repository, result.Profile.ID, "incomes")
	if err != nil {
		return UserDataExport{}, err
	}
	return result, nil
}

func loadExportProfile(ctx context.Context, database interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, subject string) (UserDataExport, error) {
	var result UserDataExport
	result.Format = "bflow-user-data-export-v1"
	var name *string
	err := database.QueryRow(ctx, `SELECT id::text,email,name,language,email_verified,created_at,status FROM users WHERE cognito_sub=$1`, subject).
		Scan(&result.Profile.ID, &result.Profile.Email, &name, &result.Profile.Language, &result.Profile.Verified, &result.Profile.CreatedAt, &result.Profile.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserDataExport{}, ErrUserNotFound
	}
	if err != nil {
		return UserDataExport{}, fmt.Errorf("load data export profile: %w", err)
	}
	result.Profile.Name = name
	result.Wallets = make([]ExportWallet, 0)
	result.Expenses = make([]ExportTransaction, 0)
	result.Incomes = make([]ExportTransaction, 0)
	return result, nil
}

func exportNumber(value string) json.Number { return json.Number(value) }
