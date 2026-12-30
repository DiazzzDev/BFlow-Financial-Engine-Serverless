package files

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
)

type fileDatabase interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct{ database fileDatabase }

// NewRepository constructs the PostgreSQL-backed file repository.
func NewRepository(database fileDatabase) Repository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, resolveFileUserSQL, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve active file user: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresRepository) CreatePending(ctx context.Context, file File) error {
	_, err := repository.database.Exec(ctx, insertStoredFileSQL, file.ID, file.UserID, file.ObjectKey,
		file.OriginalFilename, file.ContentType, file.SizeBytes, file.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert pending stored file: %w", err)
	}
	return nil
}

func (repository *postgresRepository) CreatePendingInTransaction(ctx context.Context, tx idempotency.Transaction, file File) error {
	_, err := tx.Exec(ctx, insertStoredFileSQL, file.ID, file.UserID, file.ObjectKey,
		file.OriginalFilename, file.ContentType, file.SizeBytes, file.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert pending stored file: %w", err)
	}
	return nil
}

func (repository *postgresRepository) CreateUploaded(ctx context.Context, file File) (File, error) {
	if err := repository.database.QueryRow(ctx, insertUploadedFileSQL, file.ID, file.UserID, file.ObjectKey,
		file.OriginalFilename, file.ContentType, file.SizeBytes, file.CreatedAt).Scan(&file.CreatedAt); err != nil {
		return File{}, fmt.Errorf("insert uploaded stored file: %w", err)
	}
	file.Status = "UPLOADED"
	return file, nil
}

func (repository *postgresRepository) FindForUser(ctx context.Context, userID, fileID string) (File, error) {
	file, err := scanFile(repository.database.QueryRow(ctx, selectStoredFileSQL, fileID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrFileAccessDenied
	}
	if err != nil {
		return File{}, fmt.Errorf("query stored file: %w", err)
	}
	return file, nil
}

func (repository *postgresRepository) MarkStatus(ctx context.Context, fileID, status string) (File, error) {
	file, err := scanFile(repository.database.QueryRow(ctx, updateStoredFileStatusSQL, fileID, status))
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "File not found.", nil)
	}
	if err != nil {
		return File{}, fmt.Errorf("update stored file status: %w", err)
	}
	return file, nil
}

type fileRow interface{ Scan(...any) error }

func scanFile(row fileRow) (File, error) {
	var file File
	err := row.Scan(&file.ID, &file.UserID, &file.ObjectKey, &file.OriginalFilename,
		&file.ContentType, &file.SizeBytes, &file.Status, &file.CreatedAt)
	return file, err
}

const resolveFileUserSQL = `SELECT id::text,status FROM users WHERE cognito_sub=$1`
const insertStoredFileSQL = `
	INSERT INTO stored_files(id,user_id,object_key,original_filename,content_type,size_bytes,status,created_at,updated_at)
	VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,'PENDING',$7,$7)`
const insertUploadedFileSQL = `
	INSERT INTO stored_files(id,user_id,object_key,original_filename,content_type,size_bytes,status,created_at,updated_at)
	VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,'UPLOADED',$7,$7) RETURNING created_at`
const selectStoredFileSQL = `
	SELECT id::text,user_id::text,object_key,original_filename,content_type,size_bytes,status,created_at
	FROM stored_files WHERE id=$1::uuid AND user_id=$2::uuid`
const updateStoredFileStatusSQL = `
	UPDATE stored_files SET status=$2,updated_at=now() WHERE id=$1::uuid
	RETURNING id::text,user_id::text,object_key,original_filename,content_type,size_bytes,status,created_at`
