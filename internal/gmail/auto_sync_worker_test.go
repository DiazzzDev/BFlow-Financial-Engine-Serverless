package gmail

import (
	"context"
	"log/slog"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type duplicateAutoSyncRepository struct{ Repository }

func (duplicateAutoSyncRepository) ClaimAutoSync(context.Context, string, time.Time, time.Time) (bool, error) {
	return false, nil
}

func TestAutoSyncWorkerAcknowledgesAlreadyClaimedMessage(t *testing.T) {
	message, err := json.Marshal(AutoSyncMessage{JobName: "gmailAutoSync", UserID: "user", WalletID: "wallet",
		IntegrationID: "integration", LogicalRunID: "run", IdempotencyKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	worker := &AutoSyncWorker{repository: duplicateAutoSyncRepository{}, logger: slog.Default(), now: time.Now}
	if err := worker.process(context.Background(), string(message)); err != nil {
		t.Fatalf("duplicate message should be acknowledged: %v", err)
	}
}

func TestAutoSyncWorkerRejectsIncompleteMessage(t *testing.T) {
	worker := &AutoSyncWorker{repository: duplicateAutoSyncRepository{}, logger: slog.Default(), now: time.Now}
	if err := worker.process(context.Background(), `{"jobName":"gmailAutoSync"}`); err == nil {
		t.Fatal("expected invalid message error")
	}
}
