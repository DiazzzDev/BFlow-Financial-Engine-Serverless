package receipts

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type receiptDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct {
	database receiptDatabase
	beginner pg.Beginner
}

// NewRepository constructs a new Repository.
func NewRepository(database receiptDatabase, beginner pg.Beginner) Repository {
	return &postgresRepository{database: database, beginner: beginner}
}

func (repository *postgresRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, resolveReceiptUserSQL, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve receipt owner: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresRepository) Register(ctx context.Context, userID string, input RegisterInput) (Receipt, error) {
	var receipt Receipt
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		var objectKey, fileStatus string
		if err := tx.QueryRow(ctx, receiptFileSQL, input.FileID, userID).Scan(&objectKey, &fileStatus); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewAPIError(403, "FORBIDDEN", "File not found or access denied.", err)
		} else if err != nil {
			return fmt.Errorf("load receipt file: %w", err)
		}
		if fileStatus != "UPLOADED" {
			return httpx.NewAPIError(409, "CONFLICT", "Receipt file is not uploaded.", nil)
		}
		walletID, err := resolveReceiptWallet(ctx, tx, userID, input.WalletID)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, insertReceiptSQL, userID, input.FileID, walletID).Scan(&receipt.ID, &receipt.CreatedAt); err != nil {
			return fmt.Errorf("insert receipt upload: %w", err)
		}
		receipt.UserID, receipt.FileID, receipt.ObjectKey, receipt.WalletID, receipt.Status = userID, input.FileID, objectKey, walletID, StatusReceived
		return nil
	})
	if err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

func resolveReceiptWallet(ctx context.Context, tx pgx.Tx, userID, requested string) (string, error) {
	var walletID string
	query := receiptDefaultWalletSQL
	args := []any{userID}
	if requested != "" {
		query = receiptRequestedWalletSQL
		args = []any{requested, userID}
	}
	err := tx.QueryRow(ctx, query, args...).Scan(&walletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.NewAPIError(403, "FORBIDDEN", "Wallet access denied.", err)
	}
	if err != nil {
		return "", fmt.Errorf("resolve receipt wallet: %w", err)
	}
	return walletID, nil
}

func (repository *postgresRepository) Get(ctx context.Context, userID, receiptID string) (Receipt, error) {
	receipt, err := scanReceipt(repository.database.QueryRow(ctx, receiptByUserSQL, receiptID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Receipt not found or access denied.", err)
	}
	if err != nil {
		return Receipt{}, fmt.Errorf("query receipt status: %w", err)
	}
	return receipt, nil
}

func (repository *postgresRepository) Confirm(ctx context.Context, userID, receiptID string, create func(idempotency.Transaction, Receipt) (Confirmation, error)) (Receipt, error) {
	var updated Receipt
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		receipt, err := scanReceipt(tx.QueryRow(ctx, receiptForUpdateSQL, receiptID, userID))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Receipt not found or access denied.", err)
		}
		if err != nil {
			return fmt.Errorf("lock receipt for confirmation: %w", err)
		}
		confirmation, err := create(tx, receipt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, confirmReceiptSQL, receiptID, confirmation.Type, confirmation.ID); err != nil {
			return fmt.Errorf("save confirmed receipt: %w", err)
		}
		receipt.Status, receipt.ResultingTransactionID = StatusConfirmed, &confirmation.ID
		updated = receipt
		return nil
	})
	if err != nil {
		return Receipt{}, err
	}
	return updated, nil
}

func (repository *postgresRepository) Discard(ctx context.Context, userID, receiptID string, deleteObject func(string) error) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		receipt, err := scanReceipt(tx.QueryRow(ctx, receiptForUpdateSQL, receiptID, userID))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Receipt not found or access denied.", err)
		}
		if err != nil {
			return fmt.Errorf("lock receipt for discard: %w", err)
		}
		if receipt.Status == StatusConfirmed {
			return httpx.NewAPIError(409, "CONFLICT", "Confirmed receipts cannot be discarded.", nil)
		}
		if err := deleteObject(receipt.ObjectKey); err != nil {
			return fmt.Errorf("delete discarded receipt object: %w", err)
		}
		if _, err := tx.Exec(ctx, discardReceiptSQL, receiptID); err != nil {
			return fmt.Errorf("mark receipt discarded: %w", err)
		}
		return nil
	})
}

func (repository *postgresRepository) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	result := "SUCCESS"
	if status >= 400 {
		result = "FAILURE"
	}
	_, err := repository.database.Exec(ctx, receiptAuditSQL, userID, method, path, status, result)
	if err != nil {
		return fmt.Errorf("record receipt audit: %w", err)
	}
	return nil
}

func (repository *postgresRepository) FindForRequest(ctx context.Context, receiptID string) (Receipt, error) {
	return scanReceipt(repository.database.QueryRow(ctx, receiptForRequestSQL, receiptID))
}

func (repository *postgresRepository) MarkProcessing(ctx context.Context, receiptID, jobID string) error {
	_, err := repository.database.Exec(ctx, markReceiptProcessingSQL, receiptID, jobID)
	if err != nil {
		return fmt.Errorf("update receipt to processing: %w", err)
	}
	return nil
}

func (repository *postgresRepository) FindByTextractJob(ctx context.Context, jobID string) (Receipt, error) {
	var receipt Receipt
	err := repository.database.QueryRow(ctx, receiptByJobSQL, jobID).Scan(&receipt.ID, &receipt.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, ErrReceiptNotFound
	}
	if err != nil {
		return Receipt{}, fmt.Errorf("query receipt by Textract job: %w", err)
	}
	return receipt, nil
}

func (repository *postgresRepository) MarkExtracted(ctx context.Context, receiptID string, extraction Extraction) error {
	_, err := repository.database.Exec(ctx, markReceiptExtractedSQL, receiptID, extraction.Type,
		extraction.Title, extraction.Amount, extraction.Date, extraction.Confidence, extraction.RawPayloadJSON)
	if err != nil {
		return fmt.Errorf("update extracted receipt: %w", err)
	}
	return nil
}

func (repository *postgresRepository) MarkFailed(ctx context.Context, receiptID, reason string) error {
	_, err := repository.database.Exec(ctx, markReceiptFailedSQL, receiptID, reason)
	if err != nil {
		return fmt.Errorf("update failed receipt: %w", err)
	}
	return nil
}

func scanReceipt(row pgx.Row) (Receipt, error) {
	var receipt Receipt
	var suggestedType, suggestedTitle, amount, categoryID, suggestedDate, failureReason, resultingID pgtype.Text
	var confidence pgtype.Float8
	err := row.Scan(&receipt.ID, &receipt.UserID, &receipt.FileID, &receipt.ObjectKey, &receipt.WalletID,
		&receipt.Status, &receipt.TextractJobID, &suggestedType, &suggestedTitle, &amount,
		&categoryID, &suggestedDate, &confidence, &failureReason, &resultingID, &receipt.CreatedAt)
	if err != nil {
		return Receipt{}, err
	}
	receipt.SuggestedType = nullableText(suggestedType)
	receipt.SuggestedTitle = nullableText(suggestedTitle)
	receipt.SuggestedAmount = nullableText(amount)
	receipt.SuggestedCategoryID = nullableText(categoryID)
	receipt.SuggestedDate = nullableText(suggestedDate)
	receipt.FailureReason = nullableText(failureReason)
	receipt.ResultingTransactionID = nullableText(resultingID)
	if confidence.Valid {
		receipt.ConfidenceScore = &confidence.Float64
	}
	return receipt, nil
}

func nullableText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

const resolveReceiptUserSQL = `SELECT id::text,status FROM users WHERE cognito_sub=$1`
const receiptFileSQL = `SELECT object_key,status FROM stored_files WHERE id=$1::uuid AND user_id=$2::uuid`
const receiptDefaultWalletSQL = `
	SELECT wallet_id::text FROM wallet_users WHERE user_id=$1::uuid AND role='OWNER'
	ORDER BY is_default DESC,created_at ASC LIMIT 1`
const receiptRequestedWalletSQL = `
	SELECT wallet_id::text FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid`
const insertReceiptSQL = `
	INSERT INTO receipt_uploads(user_id,stored_file_id,wallet_id,status)
	VALUES($1::uuid,$2::uuid,$3::uuid,'RECEIVED') RETURNING id::text,created_at`
const receiptSelect = `
	SELECT r.id::text,r.user_id::text,r.stored_file_id::text,f.object_key,r.wallet_id::text,
	 r.status,COALESCE(r.textract_job_id,''),r.suggested_type,r.suggested_title,r.suggested_amount::text,
	 r.suggested_category_id::text,r.suggested_date::text,r.confidence_score::float8,r.failure_reason,
	 r.resulting_transaction_id::text,r.created_at
	FROM receipt_uploads r JOIN stored_files f ON f.id=r.stored_file_id `
const receiptByUserSQL = receiptSelect + `WHERE r.id=$1::uuid AND r.user_id=$2::uuid`
const receiptForUpdateSQL = receiptByUserSQL + ` FOR UPDATE OF r`
const receiptForRequestSQL = receiptSelect + `WHERE r.id=$1::uuid`
const receiptByJobSQL = `SELECT id::text,status FROM receipt_uploads WHERE textract_job_id=$1`
const confirmReceiptSQL = `
	UPDATE receipt_uploads SET status='CONFIRMED',resulting_transaction_type=$2,resulting_transaction_id=$3::uuid,updated_at=now()
	WHERE id=$1::uuid AND status='EXTRACTED'`
const discardReceiptSQL = `UPDATE receipt_uploads SET status='DISCARDED',updated_at=now() WHERE id=$1::uuid`
const markReceiptProcessingSQL = `
	UPDATE receipt_uploads SET status='PROCESSING',textract_job_id=$2,updated_at=now()
	WHERE id=$1::uuid AND status='RECEIVED'`
const markReceiptExtractedSQL = `
	UPDATE receipt_uploads SET status='EXTRACTED',suggested_type=$2,suggested_title=$3,
	 suggested_amount=$4::numeric,suggested_date=$5::date,confidence_score=$6,
	 raw_ocr_payload=$7::jsonb,updated_at=now() WHERE id=$1::uuid AND status='PROCESSING'`
const markReceiptFailedSQL = `
	UPDATE receipt_uploads SET status='FAILED',failure_reason=$2,updated_at=now()
	WHERE id=$1::uuid AND status='PROCESSING'`
const receiptAuditSQL = `
	INSERT INTO audit_records(id,user_id,actor_type,source,http_method,path,resource_type,http_status,result,created_at)
	VALUES(gen_random_uuid(),$1::uuid,'USER','WEB',$2,$3,'RECEIPT',$4,$5,now())`
