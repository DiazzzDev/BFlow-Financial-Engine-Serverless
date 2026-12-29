package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

type storedFile struct {
	ID        string
	UserID    string
	ObjectKey string
}

const orphanedStoredFilesSQL = `
	SELECT sf.id::text, sf.user_id::text, sf.object_key
	FROM stored_files sf
	WHERE ((sf.status='PENDING' AND sf.created_at < $1)
	    OR (sf.status='UPLOADED' AND sf.created_at < $2))
	  AND NOT EXISTS (SELECT 1 FROM expenses e WHERE e.receipt_file_id=sf.id)
	  AND NOT EXISTS (SELECT 1 FROM incomes i WHERE i.receipt_file_id=sf.id)
	  AND NOT EXISTS (SELECT 1 FROM receipt_uploads ru WHERE ru.stored_file_id=sf.id)
	ORDER BY sf.created_at ASC, sf.id ASC
	FOR UPDATE OF sf`

const deleteStoredFileSQL = `DELETE FROM stored_files WHERE id=$1::uuid`

const recordStoredFileCleanupSQL = `
	INSERT INTO audit_records (id,user_id,actor_type,source,http_method,path,
	 resource_type,http_status,result,correlation_id,created_at)
	VALUES (gen_random_uuid(),$1::uuid,'SYSTEM','INTERNAL','DELETE',
	 '/jobs/storedFileCleanup','STORED_FILES',204,'SUCCESS',$2,now())`

func (repository *postgresRepository) PurgeOrphanedFiles(
	ctx context.Context,
	pendingCutoff time.Time,
	unreferencedCutoff time.Time,
	deleteObject func(context.Context, storedFile) error,
) (removed []string, err error) {
	if repository.beginner == nil {
		return nil, fmt.Errorf("purge orphaned files: PostgreSQL transaction support is required")
	}
	if deleteObject == nil {
		return nil, fmt.Errorf("purge orphaned files: object deletion is required")
	}
	err = pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		candidates, queryErr := loadOrphanedStoredFiles(ctx, tx, pendingCutoff, unreferencedCutoff)
		if queryErr != nil {
			return queryErr
		}
		for _, candidate := range candidates {
			if deleteErr := deleteObject(ctx, candidate); deleteErr != nil {
				return fmt.Errorf("delete orphaned stored file %s object: %w", candidate.ID, deleteErr)
			}
			command, execErr := tx.Exec(ctx, deleteStoredFileSQL, candidate.ID)
			if execErr != nil {
				return fmt.Errorf("delete orphaned stored file %s record: %w", candidate.ID, execErr)
			}
			if command.RowsAffected() != 1 {
				return fmt.Errorf("delete orphaned stored file %s record: row disappeared", candidate.ID)
			}
			correlationID := "storedFileCleanup:" + candidate.ID
			if _, execErr := tx.Exec(ctx, recordStoredFileCleanupSQL, candidate.UserID, correlationID); execErr != nil {
				return fmt.Errorf("audit orphaned stored file %s removal: %w", candidate.ID, execErr)
			}
			removed = append(removed, candidate.ID)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("purge orphaned stored files: %w", err)
	}
	return removed, nil
}

func loadOrphanedStoredFiles(ctx context.Context, tx pgx.Tx, pendingCutoff, unreferencedCutoff time.Time) ([]storedFile, error) {
	rows, err := tx.Query(ctx, orphanedStoredFilesSQL, pendingCutoff, unreferencedCutoff)
	if err != nil {
		return nil, fmt.Errorf("select unreferenced stored files: %w", err)
	}
	defer rows.Close()
	files := make([]storedFile, 0)
	for rows.Next() {
		var file storedFile
		if err := rows.Scan(&file.ID, &file.UserID, &file.ObjectKey); err != nil {
			return nil, fmt.Errorf("scan unreferenced stored file: %w", err)
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read unreferenced stored files: %w", err)
	}
	return files, nil
}
