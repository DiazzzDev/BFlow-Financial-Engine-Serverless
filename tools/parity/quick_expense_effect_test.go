package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuickExpenseSESFailureDoesNotRollbackMonolithBehavior(t *testing.T) {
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
	rejectedBefore := sesStubRejections(t, config)
	setSESStubFailures(t, config, 1)
	responses := submitQuickExpenseFailure(t, quickExpenseFailureInput{
		ctx: ctx, config: config, handler: handler, token: token, path: path, key: key,
	})
	monoExpenseID, goExpenseID = responses.monolithID, responses.goID
	monoNoticeIDs = newIDs(t, ctx, beforeMono, budgetNotificationIDs(t, ctx, mono))
	goNoticeIDs = newIDs(t, ctx, beforeGo, budgetNotificationIDs(t, ctx, goAdmin))
	assertQuickExpenseFailureEffects(t, quickExpenseFailureEvidence{
		ctx: ctx, config: config, mono: mono, goAdmin: goAdmin,
		rejectedBefore: rejectedBefore,
		monoNoticeIDs:  monoNoticeIDs, goNoticeIDs: goNoticeIDs, notifier: notifier,
		monoExpenseRows: monoExpenseRows, goExpenseRows: goExpenseRows,
		startBalance: startBalance, auditMono: auditMono, auditGo: auditGo, path: path,
	})
	t.Log("quick-expense persists matching notification, expense, and debit after SES rejection; SES/FCM live delivery NO VERIFICADO")
}

type quickExpenseFailureInput struct {
	ctx     context.Context
	config  writeParityConfig
	handler *transactions.WriteHandler
	token   string
	path    string
	key     string
}

type quickExpenseFailureResponses struct {
	monolithID string
	goID       string
}

func submitQuickExpenseFailure(t *testing.T, input quickExpenseFailureInput) quickExpenseFailureResponses {
	t.Helper()
	body := []byte(`{"amount":800.00}`)
	monolith, err := postMonolithWithHeaders(input.config.monolithURL, input.token, input.path, body, quickHeaders(input.key))
	if err != nil {
		t.Fatal(err)
	}
	serverless, err := input.handler.Handle(input.ctx, quickEvent(input.token, "POST /api/v1/expenses/quick", input.path, body, input.key))
	if err != nil {
		t.Fatal(err)
	}
	result := quickExpenseFailureResponses{}
	if monolith.status == http.StatusOK {
		result.monolithID = writeDirectResponseID(t, monolith.body)
	}
	if serverless.StatusCode == http.StatusOK {
		result.goID = writeDirectResponseID(t, []byte(serverless.Body))
	}
	assertGeneratedWriteParity(t, monolith.status, monolith.body, serverless.StatusCode, []byte(serverless.Body))
	return result
}

type quickExpenseFailureEvidence struct {
	ctx             context.Context
	config          writeParityConfig
	mono            *pgxpool.Pool
	goAdmin         *pgxpool.Pool
	rejectedBefore  int
	monoNoticeIDs   []string
	goNoticeIDs     []string
	notifier        *persistedNotificationRecorder
	monoExpenseRows int
	goExpenseRows   int
	startBalance    string
	auditMono       int
	auditGo         int
	path            string
}

func assertQuickExpenseFailureEffects(t *testing.T, evidence quickExpenseFailureEvidence) {
	t.Helper()
	if got := sesStubRejections(t, evidence.config); got != evidence.rejectedBefore+1 {
		t.Fatalf("isolated monolith SES rejected count=%d, want %d", got, evidence.rejectedBefore+1)
	}
	assertBudgetNotificationRows(t, evidence.ctx, evidence.mono, evidence.monoNoticeIDs, evidence.goAdmin, evidence.goNoticeIDs)
	if len(evidence.notifier.items) != len(evidence.goNoticeIDs) {
		t.Fatalf("post-commit notifications dispatched=%d rows=%d", len(evidence.notifier.items), len(evidence.goNoticeIDs))
	}
	if evidence.notifier.beforeCommitFailures != len(evidence.goNoticeIDs) {
		t.Fatalf("simulated Go SES failures=%d, want one for each generated notice (%d)", evidence.notifier.beforeCommitFailures, len(evidence.goNoticeIDs))
	}
	if left, right := walletBalance(t, evidence.ctx, evidence.mono), walletBalance(t, evidence.ctx, evidence.goAdmin); left != right {
		t.Fatalf("wallet balance differs monolith/Go=%s/%s", left, right)
	}
	assertQuickExpensePersisted(t, evidence)
	if writeAuditCount(t, evidence.ctx, evidence.mono, writeParityUser, http.MethodPost, evidence.path, "EXPENSES")-evidence.auditMono !=
		writeAuditCount(t, evidence.ctx, evidence.goAdmin, writeParityUser, http.MethodPost, evidence.path, "EXPENSES")-evidence.auditGo {
		t.Fatal("quick-expense audit row counts differ")
	}
}

func assertQuickExpensePersisted(t *testing.T, evidence quickExpenseFailureEvidence) {
	t.Helper()
	monoRows, goRows := quickExpenseRows(t, evidence.ctx, evidence.mono), quickExpenseRows(t, evidence.ctx, evidence.goAdmin)
	if monoRows != evidence.monoExpenseRows+1 || goRows != evidence.goExpenseRows+1 || monoRows != goRows {
		t.Fatalf("quick-expense rows did not persist despite SES rejection: before=%d/%d after=%d/%d", evidence.monoExpenseRows, evidence.goExpenseRows, monoRows, goRows)
	}
	want := expectedBalance(evidence.startBalance, "-800.00")
	if walletBalance(t, evidence.ctx, evidence.mono) != want || walletBalance(t, evidence.ctx, evidence.goAdmin) != want {
		t.Fatalf("quick-expense debit after SES rejection differs: expected=%s monolith=%s Go=%s", want, walletBalance(t, evidence.ctx, evidence.mono), walletBalance(t, evidence.ctx, evidence.goAdmin))
	}
}

func sesStubRejections(t *testing.T, config writeParityConfig) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, config.sesStubURL+"/stats", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("read isolated SES stub stats: %v", err)
	}
	defer closeParityResponseBody(t, response)
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var stats struct {
		Rejected int `json:"rejected"`
	}
	if response.StatusCode != http.StatusOK || json.Unmarshal(body, &stats) != nil {
		t.Fatalf("read isolated SES stub stats status=%d body=%s", response.StatusCode, body)
	}
	return stats.Rejected
}

func setSESStubFailures(t *testing.T, config writeParityConfig, count int) {
	t.Helper()
	if config.sesStubURL == "" {
		t.Fatal("isolated SES stub URL is required to inject a monolith provider failure")
	}
	set := func(value string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, config.sesStubURL+"/__control/fail-next", strings.NewReader(value))
		if err != nil {
			t.Fatal(err)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			t.Fatalf("configure isolated SES stub: %v", err)
		}
		defer closeParityResponseBody(t, response)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("configure isolated SES stub status=%d, want 200", response.StatusCode)
		}
	}
	set(fmt.Sprint(count))
	t.Cleanup(func() { set("0") })
}

func closeParityResponseBody(t *testing.T, response *http.Response) {
	t.Helper()
	if err := response.Body.Close(); err != nil {
		t.Errorf("close HTTP response body: %v", err)
	}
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
	database             *pgxpool.Pool
	items                []effects.Notification
	failBeforeCommit     bool
	beforeCommitFailures int
}

func (recorder *persistedNotificationRecorder) BeforeCommit(context.Context, effects.Notification) error {
	if recorder.failBeforeCommit {
		recorder.beforeCommitFailures++
		return nil // monolith logs SES failure and keeps the notification transaction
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
