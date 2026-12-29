package gmail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *postgresRepository) QueueAutoSync(ctx context.Context, account ConnectedAccount, runID string) (AutoSyncMessage, bool, error) {
	keyDigest := sha256.Sum256([]byte(runID + ":" + account.UserID + ":" + account.IntegrationID))
	key := hex.EncodeToString(keyDigest[:])
	err := repository.database.QueryRow(ctx, `
		INSERT INTO gmail_auto_sync_jobs(idempotency_key,job_name,user_id,integration_id,wallet_id,logical_run_id,state)
		VALUES($1,'gmailAutoSync',$2::uuid,$3::uuid,$4::uuid,$5,'QUEUED')
		ON CONFLICT(logical_run_id,user_id,integration_id) DO UPDATE SET updated_at=now()
		WHERE gmail_auto_sync_jobs.state='QUEUED'
		RETURNING idempotency_key`, key, account.UserID, account.IntegrationID, account.WalletID, runID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return AutoSyncMessage{}, false, nil
	}
	if err != nil {
		return AutoSyncMessage{}, false, fmt.Errorf("queue Gmail auto-sync job: %w", err)
	}
	return AutoSyncMessage{JobName: "gmailAutoSync", UserID: account.UserID, WalletID: account.WalletID,
		IntegrationID: account.IntegrationID, LogicalRunID: runID, IdempotencyKey: key}, true, nil
}

func (repository *postgresRepository) ClaimAutoSync(ctx context.Context, key string, now, expired time.Time) (bool, error) {
	tag, err := repository.database.Exec(ctx, `
		UPDATE gmail_auto_sync_jobs SET state='IN_PROGRESS',updated_at=$2
		WHERE idempotency_key=$1 AND (state='QUEUED' OR (state='IN_PROGRESS' AND updated_at<$3))`, key, now, expired)
	if err != nil {
		return false, fmt.Errorf("claim Gmail auto-sync job: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (repository *postgresRepository) CompleteAutoSync(ctx context.Context, key string) error {
	tag, err := repository.database.Exec(ctx, `
		UPDATE gmail_auto_sync_jobs SET state='COMPLETED',updated_at=now()
		WHERE idempotency_key=$1 AND state='IN_PROGRESS'`, key)
	if err != nil {
		return fmt.Errorf("complete Gmail auto-sync job: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrAutoSyncStateChanged
	}
	return nil
}
