package gmail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (repository *postgresRepository) HasMessageImport(ctx context.Context, userID, messageID string) (bool, error) {
	var exists bool
	if err := repository.database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gmail_imports WHERE user_id=$1::uuid AND message_id=$2)`, userID, messageID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check gmail message import: %w", err)
	}
	return exists, nil
}

func (repository *postgresRepository) CreateImport(ctx context.Context, message ImportMessage) (string, bool, error) {
	var id string
	err := repository.database.QueryRow(ctx, `
		INSERT INTO gmail_imports(user_id,integration_id,wallet_id,message_id,message_dedup_key,attachment_id,status)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4,$1||':'||$4,$5,'QUEUED')
		ON CONFLICT DO NOTHING RETURNING id::text`, message.UserID, message.IntegrationID, message.WalletID, message.MessageID, message.AttachmentID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("create gmail import: %w", err)
	}
	return id, true, nil
}

func (repository *postgresRepository) DeleteImport(ctx context.Context, importID string) error {
	if _, err := repository.database.Exec(ctx, `DELETE FROM gmail_imports WHERE id=$1::uuid`, importID); err != nil {
		return fmt.Errorf("delete unqueued gmail import: %w", err)
	}
	return nil
}

func (repository *postgresRepository) ImportMessage(ctx context.Context, message ImportMessage) (ImportMessage, Integration, User, bool, error) {
	const query = `
		SELECT i.id::text,i.user_id::text,i.wallet_id::text,i.integration_id::text,i.message_id,i.attachment_id,
		       gi.encrypted_refresh_token,gi.status,u.email,u.name,u.language
		FROM gmail_imports i JOIN gmail_integrations gi ON gi.id=i.integration_id
		JOIN users u ON u.id=i.user_id
		WHERE i.id=$1::uuid AND i.user_id=$2::uuid AND i.wallet_id=$3::uuid AND i.integration_id=$4::uuid
		  AND i.message_id=$5 AND i.attachment_id=$6`
	var stored ImportMessage
	var integration Integration
	var user User
	err := repository.database.QueryRow(ctx, query, message.ImportID, message.UserID, message.WalletID, message.IntegrationID, message.MessageID, message.AttachmentID).
		Scan(&stored.ImportID, &stored.UserID, &stored.WalletID, &stored.IntegrationID, &stored.MessageID, &stored.AttachmentID,
			&integration.EncryptedRefreshToken, &integration.Status, &user.Email, &user.Name, &user.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return ImportMessage{}, Integration{}, User{}, false, nil
	}
	if err != nil {
		return ImportMessage{}, Integration{}, User{}, false, fmt.Errorf("load gmail import message: %w", err)
	}
	stored.MIMEType = message.MIMEType
	integration.ID, integration.UserID = stored.IntegrationID, stored.UserID
	user.ID = stored.UserID
	return stored, integration, user, true, nil
}

func (repository *postgresRepository) ClaimImport(ctx context.Context, importID string, now, expired time.Time) (bool, error) {
	tag, err := repository.database.Exec(ctx, `
		UPDATE gmail_imports SET status='PROCESSING',updated_at=$2
		WHERE id=$1::uuid AND (status='QUEUED' OR (status='PROCESSING' AND updated_at<$3))`, importID, now, expired)
	if err != nil {
		return false, fmt.Errorf("claim gmail import: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (repository *postgresRepository) MarkImportProcessing(ctx context.Context, importID, objectKey, textractJobID string) error {
	if _, err := repository.database.Exec(ctx, `
		UPDATE gmail_imports SET status='PROCESSING',s3_object_key=$2,textract_job_id=$3,error_code=NULL,updated_at=now()
		WHERE id=$1::uuid`, importID, objectKey, textractJobID); err != nil {
		return fmt.Errorf("save gmail Textract job: %w", err)
	}
	return nil
}

func (repository *postgresRepository) MarkImportFailed(ctx context.Context, importID, code string) error {
	if _, err := repository.database.Exec(ctx, `UPDATE gmail_imports SET status='FAILED',error_code=$2,updated_at=now() WHERE id=$1::uuid`, importID, code); err != nil {
		return fmt.Errorf("mark gmail import failed: %w", err)
	}
	return nil
}

func (repository *postgresRepository) MarkImportCompleted(ctx context.Context, importID, transactionID, transactionType string) error {
	var expenseID *string
	if transactionType == "EXPENSE" {
		expenseID = &transactionID
	}
	if _, err := repository.database.Exec(ctx, `
		UPDATE gmail_imports SET status='COMPLETED',transaction_id=$2::uuid,expense_id=$3::uuid,
		transaction_type=$4,error_code=NULL,updated_at=now() WHERE id=$1::uuid`, importID, transactionID, expenseID, transactionType); err != nil {
		return fmt.Errorf("mark gmail import completed: %w", err)
	}
	return nil
}

func (repository *postgresRepository) MarkImportCompletedInTransaction(ctx context.Context, tx idempotency.Transaction, importID, transactionID, transactionType string) error {
	var expenseID *string
	if transactionType == "EXPENSE" {
		expenseID = &transactionID
	}
	tag, err := tx.Exec(ctx, `
		UPDATE gmail_imports SET status='COMPLETED',transaction_id=$2::uuid,expense_id=$3::uuid,
		transaction_type=$4,error_code=NULL,updated_at=now() WHERE id=$1::uuid AND status='PROCESSING'`, importID, transactionID, expenseID, transactionType)
	if err != nil {
		return fmt.Errorf("mark gmail import completed in transaction: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrImportStateChanged
	}
	return nil
}

func (repository *postgresRepository) ImportByTextractJob(ctx context.Context, jobID string) (ImportMessage, bool, error) {
	var message ImportMessage
	var objectKey pgtype.Text
	err := repository.database.QueryRow(ctx, `
		SELECT i.id::text,i.user_id::text,i.wallet_id::text,i.integration_id::text,i.message_id,i.attachment_id,
		       i.s3_object_key,i.status,u.email,u.name,u.language
		FROM gmail_imports i JOIN users u ON u.id=i.user_id WHERE i.textract_job_id=$1`, jobID).
		Scan(&message.ImportID, &message.UserID, &message.WalletID, &message.IntegrationID, &message.MessageID, &message.AttachmentID,
			&objectKey, &message.Status, &message.User.Email, &message.User.Name, &message.User.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return ImportMessage{}, false, nil
	}
	if err != nil {
		return ImportMessage{}, false, fmt.Errorf("find gmail import for Textract job: %w", err)
	}
	if objectKey.Valid {
		message.S3ObjectKey = objectKey.String
	}
	message.User.ID = message.UserID
	return message, true, nil
}

func (repository *postgresRepository) loadUser(ctx context.Context, userID string) (User, error) {
	var user User
	user.ID = userID
	err := repository.database.QueryRow(ctx, `SELECT email,name,language FROM users WHERE id=$1::uuid`, userID).Scan(&user.Email, &user.Name, &user.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, authz.ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load gmail user: %w", err)
	}
	return user, nil
}

func optionalText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
