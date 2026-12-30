package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	writeParityWallet          = "00000000-0000-4000-8000-000000000201"
	writeParityExpenseCategory = "00000000-0000-4000-8000-000000000301"
	writeParityIncomeCategory  = "00000000-0000-4000-8000-000000000302"
	writeParityUser            = "00000000-0000-4000-8000-000000000101"
)

//nolint:funlen,gocyclo // This parity flow shares fixtures and checks each CRUD result against both databases.
func TestTransactionWriteParityCRUD(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	name := fmt.Sprintf("Q12-%d", time.Now().UnixNano())
	cleanupQ12(t, ctx, mono, name)
	cleanupQ12(t, ctx, goAdmin, name)
	t.Cleanup(ensureWritePlan(t, ctx, mono))
	t.Cleanup(ensureWritePlan(t, ctx, goAdmin))
	monoBalance, goBalance := walletBalance(t, ctx, mono), walletBalance(t, ctx, goDB)
	if monoBalance != goBalance {
		t.Fatalf("fixture wallet balances differ before Q12: monolith=%s Go=%s", monoBalance, goBalance)
	}
	t.Cleanup(func() { cleanupQ12(t, ctx, mono, name); cleanupQ12(t, ctx, goAdmin, name) })
	token := accessToken(t, config, time.Now())
	incomeHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "income", nil)
	expenseHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	date := businessDate(t)

	incomeKey := name + "-income"
	incomeBody := []byte(fmt.Sprintf(`{"title":%q,"amount":75.00,"date":%q,"walletId":%q,"categoryId":%q,"recurring":true,"recurrencePattern":"MONTHLY"}`, name+" income", date, writeParityWallet, writeParityIncomeCategory))
	monoIncomeAuditBefore := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, "/api/v1/incomes", "INCOMES")
	goIncomeAuditBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, "/api/v1/incomes", "INCOMES")
	monoCreated, err := postMonolithWithHeaders(config.monolithURL, token, "/api/v1/incomes", incomeBody, map[string]string{"Idempotency-Key": incomeKey})
	if err != nil {
		t.Fatal(err)
	}
	goCreated, err := incomeHandler.Handle(ctx, financialWriteEvent(token, "POST /api/v1/incomes", "/api/v1/incomes", http.MethodPost, nil, incomeBody, incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoCreated.status, monoCreated.body, goCreated.StatusCode, []byte(goCreated.Body))
	incomeID, goIncomeID := writeResponseID(t, monoCreated.body), writeResponseID(t, []byte(goCreated.Body))
	assertTransactionRowsEqual(t, ctx, mono, incomeID, goDB, goIncomeID, "incomes")
	monoRecurringID, goRecurringID := transactionRecurringID(t, ctx, mono, incomeID, "incomes"), transactionRecurringID(t, ctx, goDB, goIncomeID, "incomes")
	assertRecurringRowsEqual(t, ctx, mono, monoRecurringID, goDB, goRecurringID)
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "75.00")
	monoReplay, err := postMonolithWithHeaders(config.monolithURL, token, "/api/v1/incomes", incomeBody, map[string]string{"Idempotency-Key": incomeKey})
	if err != nil {
		t.Fatal(err)
	}
	goReplay, err := incomeHandler.Handle(ctx, financialWriteEvent(token, "POST /api/v1/incomes", "/api/v1/incomes", http.MethodPost, nil, incomeBody, incomeKey))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(monoCreated.body, monoReplay.body) || !bytes.Equal([]byte(goCreated.Body), []byte(goReplay.Body)) {
		t.Fatalf("idempotent replay changed response bytes: monolith=%s Go=%s", monoReplay.body, goReplay.Body)
	}
	assertWriteAuditParity(t, ctx, mono, goAdmin, writeParityUser, http.MethodPost, "/api/v1/incomes", "INCOMES", http.StatusCreated, monoIncomeAuditBefore, goIncomeAuditBefore)

	incomeUpdateBody := []byte(fmt.Sprintf(`{"title":%q,"amount":125.00,"date":%q,"walletId":%q,"categoryId":%q,"recurring":false}`, name+" income updated", date, writeParityWallet, writeParityIncomeCategory))
	monoUpdated, err := requestMonolith(config.monolithURL, token, http.MethodPut, "/api/v1/incomes/"+incomeID, incomeUpdateBody)
	if err != nil {
		t.Fatal(err)
	}
	goUpdated, err := incomeHandler.Handle(ctx, financialWriteEvent(token, "PUT /api/v1/incomes/{id}", "/api/v1/incomes/"+goIncomeID, http.MethodPut, map[string]string{"id": goIncomeID}, incomeUpdateBody, ""))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoUpdated.status, monoUpdated.body, goUpdated.StatusCode, []byte(goUpdated.Body))
	assertTransactionRowsEqual(t, ctx, mono, incomeID, goDB, goIncomeID, "incomes")
	assertRecurringRowsEqual(t, ctx, mono, monoRecurringID, goDB, goRecurringID)
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "125.00")

	monoDeleted, err := requestMonolith(config.monolithURL, token, http.MethodDelete, "/api/v1/incomes/"+incomeID, nil)
	if err != nil {
		t.Fatal(err)
	}
	goDeleted, err := incomeHandler.Handle(ctx, financialWriteEvent(token, "DELETE /api/v1/incomes/{id}", "/api/v1/incomes/"+goIncomeID, http.MethodDelete, map[string]string{"id": goIncomeID}, nil, ""))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoDeleted.status, monoDeleted.body, goDeleted.StatusCode, []byte(goDeleted.Body))
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "0.00")
	assertRecurringRowsEqual(t, ctx, mono, monoRecurringID, goDB, goRecurringID)

	expenseKey := name + "-expense"
	expenseBody := []byte(fmt.Sprintf(`{"title":%q,"amount":30.00,"date":%q,"walletId":%q,"categoryId":%q}`, name+" expense", date, writeParityWallet, writeParityExpenseCategory))
	monoExpense, err := postMonolithWithHeaders(config.monolithURL, token, "/api/v1/expenses", expenseBody, map[string]string{"Idempotency-Key": expenseKey})
	if err != nil {
		t.Fatal(err)
	}
	goExpense, err := expenseHandler.Handle(ctx, financialWriteEvent(token, "POST /api/v1/expenses", "/api/v1/expenses", http.MethodPost, nil, expenseBody, expenseKey))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoExpense.status, monoExpense.body, goExpense.StatusCode, []byte(goExpense.Body))
	expenseID, goExpenseID := writeResponseID(t, monoExpense.body), writeResponseID(t, []byte(goExpense.Body))
	assertTransactionRowsEqual(t, ctx, mono, expenseID, goDB, goExpenseID, "expenses")
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "-30.00")

	expenseUpdateBody := []byte(fmt.Sprintf(`{"title":%q,"amount":45.00,"date":%q,"walletId":%q,"categoryId":%q}`, name+" expense updated", date, writeParityWallet, writeParityExpenseCategory))
	monoExpenseUpdated, err := requestMonolith(config.monolithURL, token, http.MethodPut, "/api/v1/expenses/"+expenseID, expenseUpdateBody)
	if err != nil {
		t.Fatal(err)
	}
	goExpenseUpdated, err := expenseHandler.Handle(ctx, financialWriteEvent(token, "PUT /api/v1/expenses/{id}", "/api/v1/expenses/"+goExpenseID, http.MethodPut, map[string]string{"id": goExpenseID}, expenseUpdateBody, ""))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoExpenseUpdated.status, monoExpenseUpdated.body, goExpenseUpdated.StatusCode, []byte(goExpenseUpdated.Body))
	assertTransactionRowsEqual(t, ctx, mono, expenseID, goDB, goExpenseID, "expenses")
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "-45.00")

	monoExpenseDeleted, err := requestMonolith(config.monolithURL, token, http.MethodDelete, "/api/v1/expenses/"+expenseID, nil)
	if err != nil {
		t.Fatal(err)
	}
	goExpenseDeleted, err := expenseHandler.Handle(ctx, financialWriteEvent(token, "DELETE /api/v1/expenses/{id}", "/api/v1/expenses/"+goExpenseID, http.MethodDelete, map[string]string{"id": goExpenseID}, nil, ""))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoExpenseDeleted.status, monoExpenseDeleted.body, goExpenseDeleted.StatusCode, []byte(goExpenseDeleted.Body))
	assertWalletChange(t, ctx, mono, goDB, monoBalance, "0.00")
	t.Log("write parity cases: declared=8 executed=8 passed=8")
}

func TestTransactionWriteAccessAndCategoryRejections(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	token := accessToken(t, config, time.Now())
	outsider := accessTokenFor(t, config, "parity-outsider", time.Now())
	handler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	cases := []struct {
		name, token, subject, category string
		wantStatus                     int
	}{
		{name: "category type validation", token: token, subject: "parity-owner", category: writeParityIncomeCategory, wantStatus: http.StatusNotFound},
		{name: "wallet membership denied", token: outsider, subject: "parity-outsider", category: writeParityExpenseCategory, wantStatus: http.StatusForbidden},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			monoUserID := writeParityUserID(t, ctx, mono, test.subject)
			goUserID := writeParityUserID(t, ctx, goDB, test.subject)
			if monoUserID != goUserID {
				t.Fatalf("user ID differs for %s: monolith=%s Go=%s", test.subject, monoUserID, goUserID)
			}
			key := fmt.Sprintf("q12-reject-%s-%d", test.name, time.Now().UnixNano())
			body := []byte(fmt.Sprintf(`{"title":"Q12 reject %s","amount":2.00,"date":%q,"walletId":%q,"categoryId":%q}`, test.name, businessDate(t), writeParityWallet, test.category))
			monoBefore := writeAuditCount(t, ctx, mono, monoUserID, http.MethodPost, "/api/v1/expenses", "EXPENSES")
			goBefore := writeAuditCount(t, ctx, goAdmin, goUserID, http.MethodPost, "/api/v1/expenses", "EXPENSES")
			monoResult, err := postMonolithWithHeaders(config.monolithURL, test.token, "/api/v1/expenses", body, map[string]string{"Idempotency-Key": key})
			if err != nil {
				t.Fatal(err)
			}
			goResult, err := handler.Handle(ctx, financialWriteEventForSubject(test.token, test.subject, "POST /api/v1/expenses", "/api/v1/expenses", http.MethodPost, nil, body, key))
			if err != nil {
				t.Fatal(err)
			}
			assertGeneratedWriteParity(t, monoResult.status, monoResult.body, goResult.StatusCode, []byte(goResult.Body))
			if monoResult.status != test.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", monoResult.status, test.wantStatus, monoResult.body)
			}
			assertWriteAuditParity(t, ctx, mono, goAdmin, monoUserID, http.MethodPost, "/api/v1/expenses", "EXPENSES", test.wantStatus, monoBefore, goBefore)
		})
	}
	t.Cleanup(func() {
		for _, pool := range []*pgxpool.Pool{mono, goAdmin} {
			if _, err := pool.Exec(ctx, "DELETE FROM audit_records WHERE path='/api/v1/expenses' AND http_method='POST' AND resource_type='EXPENSES'"); err != nil {
				t.Errorf("cleanup Q12 rejection audits: %v", err)
			}
		}
	})
	t.Log("write parity cases: declared=2 executed=2 passed=2")
}

func writeParityUserID(t *testing.T, ctx context.Context, pool *pgxpool.Pool, subject string) string {
	t.Helper()
	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE cognito_sub=$1`, subject).Scan(&userID); err != nil {
		t.Fatalf("resolve parity user %s: %v", subject, err)
	}
	return userID
}

func TestTransactionWriteRollbackOnBudgetAlertFailure(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated admin database URL is required for rollback characterization")
	}
	ctx := context.Background()
	mono, goDB := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.goDB)
	monoAdmin, goAdmin := openWriteParityPool(t, ctx, config.monolithDB), openWriteParityPool(t, ctx, config.writeAdminDB)
	installBudgetFailureTrigger(t, ctx, monoAdmin)
	installBudgetFailureTrigger(t, ctx, goAdmin)
	t.Cleanup(func() { removeBudgetFailureTrigger(t, ctx, monoAdmin); removeBudgetFailureTrigger(t, ctx, goAdmin) })
	startBalance := walletBalance(t, ctx, mono)
	name := fmt.Sprintf("Q12 rollback %d", time.Now().UnixNano())
	key := fmt.Sprintf("q12-rollback-%d", time.Now().UnixNano())
	body := []byte(fmt.Sprintf(`{"title":%q,"amount":1500.00,"date":%q,"walletId":%q,"categoryId":%q}`, name, businessDate(t), writeParityWallet, writeParityExpenseCategory))
	token := accessToken(t, config, time.Now())
	monoBefore := writeAuditCount(t, ctx, mono, writeParityUser, http.MethodPost, "/api/v1/expenses", "EXPENSES")
	goBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, "/api/v1/expenses", "EXPENSES")
	monoResult, err := postMonolithWithHeaders(config.monolithURL, token, "/api/v1/expenses", body, map[string]string{"Idempotency-Key": key})
	if err != nil {
		t.Fatal(err)
	}
	handler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	goResult, err := handler.Handle(ctx, financialWriteEvent(token, "POST /api/v1/expenses", "/api/v1/expenses", http.MethodPost, nil, body, key))
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedWriteParity(t, monoResult.status, monoResult.body, goResult.StatusCode, []byte(goResult.Body))
	if monoResult.status != http.StatusInternalServerError {
		t.Fatalf("forced alert error status=%d, want 500", monoResult.status)
	}
	assertWriteAuditParity(t, ctx, mono, goAdmin, writeParityUser, http.MethodPost, "/api/v1/expenses", "EXPENSES", http.StatusInternalServerError, monoBefore, goBefore)
	for label, pool := range map[string]*pgxpool.Pool{"monolith": mono, "Go": goDB} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM expenses WHERE title=$1", name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 || walletBalance(t, ctx, pool) != startBalance {
			t.Fatalf("%s failed request was not rolled back: rows=%d balance=%s", label, count, walletBalance(t, ctx, pool))
		}
	}
	t.Log("write parity cases: declared=1 executed=1 passed=1")
}

func TestConcurrentIncomeAndExpenseDoNotLoseWalletBalance(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	goDB := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	start := walletBalance(t, ctx, goDB)
	name := fmt.Sprintf("Q12 concurrent %d", time.Now().UnixNano())
	t.Cleanup(func() { cleanupQ12(t, ctx, goAdmin, name) })
	token := accessToken(t, config, time.Now())
	incomeHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "income", nil)
	expenseHandler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	date := businessDate(t)
	requests := []struct {
		handler     *transactions.WriteHandler
		route, path string
		body        []byte
		key         string
	}{
		{incomeHandler, "POST /api/v1/incomes", "/api/v1/incomes", []byte(fmt.Sprintf(`{"title":%q,"amount":31.00,"date":%q,"walletId":%q,"categoryId":%q}`, name+" income", date, writeParityWallet, writeParityIncomeCategory)), name + "-income"},
		{expenseHandler, "POST /api/v1/expenses", "/api/v1/expenses", []byte(fmt.Sprintf(`{"title":%q,"amount":11.00,"date":%q,"walletId":%q,"categoryId":%q}`, name+" expense", date, writeParityWallet, writeParityExpenseCategory)), name + "-expense"},
	}
	var group sync.WaitGroup
	results := make(chan error, len(requests))
	for _, item := range requests {
		group.Add(1)
		go func(item struct {
			handler     *transactions.WriteHandler
			route, path string
			body        []byte
			key         string
		}) {
			defer group.Done()
			response, err := item.handler.Handle(ctx, financialWriteEvent(token, item.route, item.path, http.MethodPost, nil, item.body, item.key))
			if err != nil {
				results <- err
				return
			}
			if response.StatusCode != http.StatusCreated {
				results <- fmt.Errorf("concurrent status=%d response=%s", response.StatusCode, response.Body)
			}
		}(item)
	}
	group.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := walletBalance(t, ctx, goDB); got != expectedBalance(start, "20.00") {
		t.Fatalf("concurrent wallet balance=%s, start=%s want start+20.00", got, start)
	}
	t.Log("concurrency: two simultaneous income/expense writes, one shared wallet, balance preserved")
}
