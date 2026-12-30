package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:funlen,gocognit,gocyclo // Both quick-write variants share fixture setup and persisted-row assertions.
func TestQuickIncomeAndExpenseParity(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	resetQuickWallet(t, ctx, mono)
	resetQuickWallet(t, ctx, goDB)
	token := accessToken(t, config, time.Now())
	incomeHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "income", nil)
	expenseHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	incomeKey, expenseKey := fmt.Sprintf("q13-quick-income-%d", time.Now().UnixNano()), fmt.Sprintf("q13-quick-expense-%d", time.Now().UnixNano())
	invalidKey := fmt.Sprintf("q13-quick-invalid-%d", time.Now().UnixNano())
	incomeBody, expenseBody := []byte(`{"amount":37.50}`), []byte(`{"amount":30.00}`)
	startBalance, startVersion := walletState(t, ctx, mono)
	if otherBalance, otherVersion := walletState(t, ctx, goDB); otherBalance != startBalance || otherVersion != startVersion {
		t.Fatalf("starting wallet state differs: monolith=(%s,%d) Go=(%s,%d)", startBalance, startVersion, otherBalance, otherVersion)
	}
	monoBudgetStatus, goBudgetStatus := budgetAlertStatus(t, ctx, mono), budgetAlertStatus(t, ctx, goDB)
	resetBudgetAlertStatus(t, ctx, mono)
	resetBudgetAlertStatus(t, ctx, goDB)
	monoNotifications, goNotifications := budgetWarningIDs(t, ctx, mono), budgetWarningIDs(t, ctx, goAdmin)
	var incomeID, goIncomeID, expenseID, goExpenseID string
	var monoNewNotifications, goNewNotifications []string
	t.Cleanup(func() {
		cleanupQuickWrite(t, ctx, mono, incomeID, expenseID, incomeKey, expenseKey, invalidKey, startBalance, startVersion, monoBudgetStatus, monoNewNotifications)
		cleanupQuickWrite(t, ctx, goAdmin, goIncomeID, goExpenseID, incomeKey, expenseKey, invalidKey, startBalance, startVersion, goBudgetStatus, goNewNotifications)
	})

	incomePath := "/api/v1/incomes/quick"
	monoMissingKeyAudit := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	goMissingKeyAudit := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	monoMissingKey, err := postMonolithWithHeaders(config.monolithURL, token, incomePath, incomeBody, nil)
	if err != nil {
		t.Fatal(err)
	}
	goMissingKey, err := incomeHandler.Handle(ctx, quickEvent(token, "POST /api/v1/incomes/quick", incomePath, incomeBody, ""))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoMissingKey.status, monoMissingKey.body, goMissingKey.StatusCode, []byte(goMissingKey.Body))
	if monoMissingKey.status != http.StatusBadRequest {
		t.Fatalf("quick missing-key status=%d, want 400", monoMissingKey.status)
	}
	if got := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, incomePath, "INCOMES"); got != monoMissingKeyAudit {
		t.Fatalf("monolith missing-key request added %d audit rows", got-monoMissingKeyAudit)
	}
	if got := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES"); got != goMissingKeyAudit {
		t.Fatalf("Go missing-key request added %d audit rows", got-goMissingKeyAudit)
	}
	monoIncomeBefore := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	goIncomeBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	monoIncome, err := postMonolithWithHeaders(config.monolithURL, token, incomePath, incomeBody, quickHeaders(incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	goIncome, err := incomeHandler.Handle(ctx, quickEvent(token, "POST /api/v1/incomes/quick", incomePath, incomeBody, incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	if monoIncome.status == http.StatusOK {
		incomeID = writeDirectResponseID(t, monoIncome.body)
	}
	if goIncome.StatusCode == http.StatusOK {
		goIncomeID = writeDirectResponseID(t, []byte(goIncome.Body))
	}
	assertGeneratedWriteParity(t, monoIncome.status, monoIncome.body, goIncome.StatusCode, []byte(goIncome.Body))
	assertQuickTransactionRows(t, ctx, mono, incomeID, goDB, goIncomeID, "Quick income", "37.50", "quick", "")
	if left, right := walletBalance(t, ctx, mono), walletBalance(t, ctx, goDB); left != right || left != expectedBalance(startBalance, "37.50") {
		t.Fatalf("quick-income balances monolith/Go=%s/%s, want %s", left, right, expectedBalance(startBalance, "37.50"))
	}
	assertWriteAuditParity(t, ctx, mono, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES", http.StatusOK, monoIncomeBefore, goIncomeBefore)
	assertQuickReplay(t, ctx, config.monolithURL, token, incomeHandler, incomePath, "POST /api/v1/incomes/quick", incomeBody, incomeKey, monoIncome.body, []byte(goIncome.Body))
	monoConflict, err := postMonolithWithHeaders(config.monolithURL, token, incomePath, []byte(`{"amount":38.50}`), quickHeaders(incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	goConflict, err := incomeHandler.Handle(ctx, quickEvent(token, "POST /api/v1/incomes/quick", incomePath, []byte(`{"amount":38.50}`), incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoConflict.status, monoConflict.body, goConflict.StatusCode, []byte(goConflict.Body))
	if monoConflict.status != http.StatusConflict {
		t.Fatalf("quick-income conflict status=%d, want 409", monoConflict.status)
	}
	monoInvalidBefore := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	goInvalidBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES")
	monoInvalid, err := postMonolithWithHeaders(config.monolithURL, token, incomePath, []byte(`{"amount":0}`), quickHeaders(invalidKey))
	if err != nil {
		t.Fatal(err)
	}
	goInvalid, err := incomeHandler.Handle(ctx, quickEvent(token, "POST /api/v1/incomes/quick", incomePath, []byte(`{"amount":0}`), invalidKey))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoInvalid.status, monoInvalid.body, goInvalid.StatusCode, []byte(goInvalid.Body))
	assertWriteAuditParity(t, ctx, mono, goAdmin, writeParityUser, http.MethodPost, incomePath, "INCOMES", http.StatusBadRequest, monoInvalidBefore, goInvalidBefore)

	expensePath := "/api/v1/expenses/quick"
	monoExpenseBefore := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, expensePath, "EXPENSES")
	goExpenseBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, expensePath, "EXPENSES")
	monoExpense, err := postMonolithWithHeaders(config.monolithURL, token, expensePath, expenseBody, quickHeaders(expenseKey))
	if err != nil {
		t.Fatal(err)
	}
	goExpense, err := expenseHandler.Handle(ctx, quickEvent(token, "POST /api/v1/expenses/quick", expensePath, expenseBody, expenseKey))
	if err != nil {
		t.Fatal(err)
	}
	if monoExpense.status == http.StatusOK {
		expenseID = writeDirectResponseID(t, monoExpense.body)
	}
	if goExpense.StatusCode == http.StatusOK {
		goExpenseID = writeDirectResponseID(t, []byte(goExpense.Body))
	}
	assertGeneratedWriteParity(t, monoExpense.status, monoExpense.body, goExpense.StatusCode, []byte(goExpense.Body))
	assertQuickTransactionRows(t, ctx, mono, expenseID, goDB, goExpenseID, "Quick expense", "30.00", "quick", "0")
	if left, right := walletBalance(t, ctx, mono), walletBalance(t, ctx, goDB); left != right || left != expectedBalance(startBalance, "7.50") {
		t.Fatalf("quick-expense balances monolith/Go=%s/%s, want %s", left, right, expectedBalance(startBalance, "7.50"))
	}
	assertWriteAuditParity(t, ctx, mono, goAdmin, writeParityUser, http.MethodPost, expensePath, "EXPENSES", http.StatusOK, monoExpenseBefore, goExpenseBefore)
	assertQuickReplay(t, ctx, config.monolithURL, token, expenseHandler, expensePath, "POST /api/v1/expenses/quick", expenseBody, expenseKey, monoExpense.body, []byte(goExpense.Body))
	monoExpenseConflict, err := postMonolithWithHeaders(config.monolithURL, token, expensePath, []byte(`{"amount":31.00}`), quickHeaders(expenseKey))
	if err != nil {
		t.Fatal(err)
	}
	goExpenseConflict, err := expenseHandler.Handle(ctx, quickEvent(token, "POST /api/v1/expenses/quick", expensePath, []byte(`{"amount":31.00}`), expenseKey))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoExpenseConflict.status, monoExpenseConflict.body, goExpenseConflict.StatusCode, []byte(goExpenseConflict.Body))
	if monoExpenseConflict.status != http.StatusConflict {
		t.Fatalf("quick-expense conflict status=%d, want 409", monoExpenseConflict.status)
	}
	monoNewNotifications = newIDs(t, ctx, monoNotifications, budgetWarningIDs(t, ctx, mono))
	goNewNotifications = newIDs(t, ctx, goNotifications, budgetWarningIDs(t, ctx, goAdmin))
	if budgetAlertStatus(t, ctx, mono) != "OK" || budgetAlertStatus(t, ctx, goDB) != "OK" || len(monoNewNotifications) != 0 || len(goNewNotifications) != 0 {
		t.Fatalf("quick-expense budget effects differ: statuses=%q/%q notifications=%v/%v", budgetAlertStatus(t, ctx, mono), budgetAlertStatus(t, ctx, goDB), monoNewNotifications, goNewNotifications)
	}
	t.Log("write parity cases: declared=8 executed=8 passed=8; replay, payload conflict, missing key and amount validation included")
}

func quickHeaders(key string) map[string]string {
	return map[string]string{"Idempotency-Key": key, "X-Correlation-Id": key}
}

func quickEvent(token, route, path string, body []byte, key string) events.APIGatewayV2HTTPRequest {
	event := financialWriteEvent(token, route, path, http.MethodPost, nil, body, key)
	event.Headers["x-correlation-id"] = key
	return event
}

func assertQuickReplay(t *testing.T, ctx context.Context, baseURL, token string, handler *transactions.WriteHandler, path, route string, body []byte, key string, monoFirst, goFirst []byte) {
	t.Helper()
	monoReplay, err := postMonolithWithHeaders(baseURL, token, path, body, quickHeaders(key))
	if err != nil {
		t.Fatal(err)
	}
	goReplay, err := handler.Handle(ctx, quickEvent(token, route, path, body, key))
	if err != nil {
		t.Fatal(err)
	}
	if monoReplay.status != http.StatusOK || goReplay.StatusCode != monoReplay.status || string(monoFirst) != string(monoReplay.body) || string(goFirst) != goReplay.Body {
		t.Fatalf("quick replay differs: monolith=(%d,%s) Go=(%d,%s)", monoReplay.status, monoReplay.body, goReplay.StatusCode, goReplay.Body)
	}
	assertGeneratedWriteParity(t, monoReplay.status, monoReplay.body, goReplay.StatusCode, []byte(goReplay.Body))
}

func writeDirectResponseID(t *testing.T, body []byte) string {
	t.Helper()
	var response struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.ID == "" {
		t.Fatalf("decode direct write response ID %s: %v", body, err)
	}
	return response.ID
}

//nolint:gocyclo // The assertion compares nullable fields from two independently persisted rows.
func assertQuickTransactionRows(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoID string, goDB *pgxpool.Pool, goID, title, amount, source, confidence string) {
	t.Helper()
	read := func(pool *pgxpool.Pool, id, table string) []string {
		var row [10]string
		err := pool.QueryRow(ctx, "SELECT title,amount::text,date::text,wallet_id::text,COALESCE(category_id::text,''),user_id::text,source,auto_generated::text,COALESCE(confidence_score::text,''),recurring::text FROM "+table+" WHERE id=$1::uuid", id).
			Scan(&row[0], &row[1], &row[2], &row[3], &row[4], &row[5], &row[6], &row[7], &row[8], &row[9])
		if err != nil {
			t.Fatal(err)
		}
		return row[:]
	}
	table := "incomes"
	if title == "Quick expense" {
		table = "expenses"
	}
	left, right := read(mono, monoID, table), read(goDB, goID, table)
	if left[0] != title || left[1] != amount || left[2] != businessDate(t) || left[3] != writeParityWallet || left[4] != "" || left[5] != writeParityUser || left[6] != source || left[7] != "true" || left[8] != confidence || left[9] != "false" || fmt.Sprint(left) != fmt.Sprint(right) {
		t.Fatalf("quick %s rows differ: monolith=%v Go=%v", title, left, right)
	}
}

func walletState(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (string, int) {
	t.Helper()
	var balance string
	var version int
	if err := pool.QueryRow(ctx, "SELECT balance::text,version FROM wallets WHERE id=$1::uuid", writeParityWallet).Scan(&balance, &version); err != nil {
		t.Fatal(err)
	}
	return balance, version
}

func resetQuickWallet(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "UPDATE wallets SET balance=1425.00,version=0 WHERE id=$1::uuid", writeParityWallet); err != nil {
		t.Fatalf("reset quick wallet fixture: %v", err)
	}
}

func budgetAlertStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(ctx, "SELECT last_alert_status FROM budgets WHERE id='00000000-0000-4000-8000-000000000701'").Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func resetBudgetAlertStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "UPDATE budgets SET last_alert_status='OK' WHERE id='00000000-0000-4000-8000-000000000701'"); err != nil {
		t.Fatal(err)
	}
}

func budgetWarningIDs(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(ctx, "SELECT id::text FROM notifications WHERE user_id=$1::uuid AND type='BUDGET_WARNING' ORDER BY id", writeParityUser)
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

func newIDs(t *testing.T, ctx context.Context, before, after []string) []string {
	t.Helper()
	seen := make(map[string]bool, len(before))
	for _, id := range before {
		seen[id] = true
	}
	added := make([]string, 0)
	for _, id := range after {
		if !seen[id] {
			added = append(added, id)
		}
	}
	return added
}

func cleanupQuickWrite(t *testing.T, ctx context.Context, pool *pgxpool.Pool, incomeID, expenseID, incomeKey, expenseKey, extraKey, balance string, version int, alertStatus string, notificationIDs []string) {
	t.Helper()
	for table, id := range map[string]string{"incomes": incomeID, "expenses": expenseID} {
		if id != "" {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE id=$1::uuid", id); err != nil {
				t.Errorf("cleanup quick %s: %v", table, err)
			}
		}
	}
	for _, id := range notificationIDs {
		if _, err := pool.Exec(ctx, "DELETE FROM notifications WHERE id=$1::uuid", id); err != nil {
			t.Errorf("cleanup quick notification: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE wallets SET balance=$1::numeric,version=$2 WHERE id=$3::uuid", balance, version, writeParityWallet); err != nil {
		t.Errorf("restore quick wallet: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE budgets SET last_alert_status=$1 WHERE id='00000000-0000-4000-8000-000000000701'", alertStatus); err != nil {
		t.Errorf("restore quick budget alert status: %v", err)
	}
	keys := []string{incomeKey, expenseKey, extraKey}
	if _, err := pool.Exec(ctx, "DELETE FROM audit_records WHERE correlation_id=ANY($1::text[])", keys); err != nil {
		t.Errorf("cleanup quick audit rows: %v", err)
	}
	for _, key := range keys {
		if _, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key=$1", key); err != nil {
			t.Errorf("cleanup quick idempotency row: %v", err)
		}
	}
}
