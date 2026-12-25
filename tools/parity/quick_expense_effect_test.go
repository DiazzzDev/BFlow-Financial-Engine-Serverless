package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuickExpenseSESFailureMatchesMonolithRollback(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	resetQuickWallet(t, ctx, mono)
	resetQuickWallet(t, ctx, goDB)
	startBalance, startVersion := walletState(t, ctx, mono)
	statuses := snapshotBudgetStatuses(t, ctx, mono)
	goStatuses := snapshotBudgetStatuses(t, ctx, goAdmin)
	resetQ20BudgetStatuses(t, ctx, mono)
	resetQ20BudgetStatuses(t, ctx, goDB)
	monoExpenseRows, goExpenseRows := quickExpenseRows(t, ctx, mono), quickExpenseRows(t, ctx, goAdmin)
	token := accessToken(t, config, time.Now())
	path, key := "/api/v1/expenses/quick", "q20-budget-effect-"+time.Now().Format("150405.000000000")
	beforeMono, beforeGo := budgetNotificationIDs(t, ctx, mono), budgetNotificationIDs(t, ctx, goAdmin)
	var monoExpenseID, goExpenseID string
	var monoNoticeIDs, goNoticeIDs []string
	t.Cleanup(func() {
		cleanupQuickWrite(t, ctx, mono, "", monoExpenseID, "", key, "", startBalance, startVersion, statuses[writeBudgetIDs[0]], monoNoticeIDs)
		restoreBudgetStatuses(t, ctx, mono, statuses)
	})
	t.Cleanup(func() {
		cleanupQuickWrite(t, ctx, goAdmin, "", goExpenseID, "", key, "", startBalance, startVersion, goStatuses[writeBudgetIDs[0]], goNoticeIDs)
		restoreBudgetStatuses(t, ctx, goAdmin, goStatuses)
	})
	notifier := &persistedNotificationRecorder{database: goAdmin, failBeforeCommit: true}
	handler := transactions.NewWriteHandlerWithNotifier(
		transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)),
		idempotency.Middleware{Pool: goDB}, "expense", nil, notifier)
	auditMono := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, path, "EXPENSES")
	auditGo := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "EXPENSES")
	body := []byte(`{"amount":800.00}`)
	monoResponse, err := postMonolithWithHeaders(config.monolithURL, token, path, body, quickHeaders(key))
	if err != nil {
		t.Fatal(err)
	}
	goResponse, err := handler.Handle(ctx, quickEvent(token, "POST /api/v1/expenses/quick", path, body, key))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoResponse.status, monoResponse.body, goResponse.StatusCode, []byte(goResponse.Body))
	if monoResponse.status == http.StatusOK {
		monoExpenseID = writeDirectResponseID(t, monoResponse.body)
	}
	if goResponse.StatusCode == http.StatusOK {
		goExpenseID = writeDirectResponseID(t, []byte(goResponse.Body))
	}
	monoNoticeIDs = newIDs(t, ctx, beforeMono, budgetNotificationIDs(t, ctx, mono))
	goNoticeIDs = newIDs(t, ctx, beforeGo, budgetNotificationIDs(t, ctx, goAdmin))
	assertBudgetNotificationRows(t, ctx, mono, monoNoticeIDs, goAdmin, goNoticeIDs)
	if len(notifier.items) != len(goNoticeIDs) {
		t.Fatalf("post-commit notifications dispatched=%d rows=%d", len(notifier.items), len(goNoticeIDs))
	}
	if left, right := walletBalance(t, ctx, mono), walletBalance(t, ctx, goAdmin); left != right {
		t.Fatalf("wallet balance differs monolith/Go=%s/%s", left, right)
	}
	if monoRows, goRows := quickExpenseRows(t, ctx, mono), quickExpenseRows(t, ctx, goAdmin); monoRows != monoExpenseRows || goRows != goExpenseRows || monoRows != goRows {
		t.Fatalf("quick-expense rows changed on failed SES delivery: before=%d/%d after=%d/%d", monoExpenseRows, goExpenseRows, monoRows, goRows)
	}
	if writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, path, "EXPENSES")-auditMono !=
		writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "EXPENSES")-auditGo {
		t.Fatal("quick-expense audit row counts differ")
	}
	t.Log("quick-expense provider-failure notification/audit rows match monolith; SES/FCM live delivery NO VERIFICADO")
}

func quickExpenseRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM expenses WHERE user_id=$1::uuid AND source='quick' AND title='Quick expense'", writeParityUser).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

var writeBudgetIDs = []string{
	"00000000-0000-4000-8000-000000000701",
	"00000000-0000-4000-8000-000000000702",
	"00000000-0000-4000-8000-000000000703",
}

func budgetNotificationIDs(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT id::text FROM notifications WHERE type LIKE 'BUDGET_%'
		AND user_id IN ('00000000-0000-4000-8000-000000000101','00000000-0000-4000-8000-000000000102') ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func assertBudgetNotificationRows(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoIDs []string, goDB *pgxpool.Pool, goIDs []string) {
	t.Helper()
	left, right := budgetNotificationValues(t, ctx, mono, monoIDs), budgetNotificationValues(t, ctx, goDB, goIDs)
	if fmt.Sprint(left) != fmt.Sprint(right) {
		t.Fatalf("budget notification rows differ monolith/Go=%v/%v", left, right)
	}
}

func budgetNotificationValues(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ids []string) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT user_id::text,type,title,message FROM notifications WHERE id=ANY($1::uuid[]) ORDER BY user_id,type,title,message`, ids)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	values := make([]string, 0)
	for rows.Next() {
		var userID, kind, title, message string
		if err := rows.Scan(&userID, &kind, &title, &message); err != nil {
			t.Fatal(err)
		}
		values = append(values, strings.Join([]string{userID, kind, title, message}, "\x00"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}

func snapshotBudgetStatuses(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	statuses := make(map[string]string, len(writeBudgetIDs))
	for _, id := range writeBudgetIDs {
		var status string
		if err := pool.QueryRow(ctx, "SELECT last_alert_status FROM budgets WHERE id=$1::uuid", id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		statuses[id] = status
	}
	return statuses
}

func resetQ20BudgetStatuses(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, id := range writeBudgetIDs {
		if _, err := pool.Exec(ctx, "UPDATE budgets SET last_alert_status='OK' WHERE id=$1::uuid", id); err != nil {
			t.Fatal(err)
		}
	}
}

func restoreBudgetStatuses(t *testing.T, ctx context.Context, pool *pgxpool.Pool, statuses map[string]string) {
	t.Helper()
	for id, status := range statuses {
		if _, err := pool.Exec(ctx, "UPDATE budgets SET last_alert_status=$1 WHERE id=$2::uuid", status, id); err != nil {
			t.Errorf("restore budget %s status: %v", id, err)
		}
	}
}

type persistedNotificationRecorder struct {
	database         *pgxpool.Pool
	items            []effects.Notification
	failBeforeCommit bool
}

func (recorder *persistedNotificationRecorder) BeforeCommit(context.Context, effects.Notification) error {
	if recorder.failBeforeCommit {
		return errors.New("isolated SES endpoint unavailable")
	}
	return nil
}

func (recorder *persistedNotificationRecorder) Dispatch(ctx context.Context, item effects.Notification) error {
	var id, userID, kind, title, message string
	err := recorder.database.QueryRow(ctx, `SELECT id::text,user_id::text,type,title,message FROM notifications WHERE id=$1::uuid`, item.ID).
		Scan(&id, &userID, &kind, &title, &message)
	if err != nil {
		return fmt.Errorf("notification is not committed before dispatch: %w", err)
	}
	if id != item.ID || userID != item.UserID || kind != item.Type || title != item.Title || message != item.Message {
		return fmt.Errorf("committed notification differs from event %s", item.ID)
	}
	recorder.items = append(recorder.items, item)
	return nil
}
