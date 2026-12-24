package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
)

func TestQuickExpenseStoresBudgetWarningInApp(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated Go write parity environment")
	}
	ctx := context.Background()
	goDB := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	resetQuickWallet(t, ctx, goDB)
	startBalance, startVersion := walletState(t, ctx, goDB)
	alertStatus := budgetAlertStatus(t, ctx, goDB)
	resetBudgetAlertStatus(t, ctx, goDB)
	beforeNotifications := budgetWarningIDs(t, ctx, goAdmin)
	key := "q13-quick-expense-alert-" + time.Now().Format("150405.000000000")
	var expenseID string
	var addedNotifications []string
	t.Cleanup(func() {
		cleanupQuickWrite(t, ctx, goAdmin, "", expenseID, "", key, "", startBalance, startVersion, alertStatus, addedNotifications)
	})
	path := "/api/v1/expenses/quick"
	handler := transactions.NewWriteHandler(transactions.NewWriteService(transactions.NewWriteRepository(goDB, goDB)), idempotency.Middleware{Pool: goDB}, "expense", nil)
	auditBefore := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "EXPENSES")
	response, err := handler.Handle(ctx, quickEvent(accessToken(t, config, time.Now()), "POST /api/v1/expenses/quick", path, []byte(`{"amount":800.00}`), key))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("quick-expense status=%d body=%s", response.StatusCode, response.Body)
	}
	expenseID = writeDirectResponseID(t, []byte(response.Body))
	if got := walletBalance(t, ctx, goDB); got != expectedBalance(startBalance, "-800.00") {
		t.Fatalf("quick-expense balance=%s, want %s", got, expectedBalance(startBalance, "-800.00"))
	}
	if got := budgetAlertStatus(t, ctx, goDB); got != "WARNING" {
		t.Fatalf("quick-expense budget status=%q, want WARNING", got)
	}
	addedNotifications = newIDs(t, ctx, beforeNotifications, budgetWarningIDs(t, ctx, goAdmin))
	if len(addedNotifications) != 1 {
		t.Fatalf("quick-expense in-app warnings=%v, want one", addedNotifications)
	}
	var kind, title, message string
	if err := goAdmin.QueryRow(ctx, "SELECT type,title,message FROM notifications WHERE id=$1::uuid", addedNotifications[0]).Scan(&kind, &title, &message); err != nil {
		t.Fatal(err)
	}
	if kind != "BUDGET_WARNING" || title != "Budget warning" || message != "You have used 82% of your budget" {
		t.Fatalf("quick-expense warning=(%s,%s,%s)", kind, title, message)
	}
	if got := writeAuditCount(t, ctx, goAdmin, writeParityUser, http.MethodPost, path, "EXPENSES"); got-auditBefore != 1 {
		t.Fatalf("quick-expense audit rows added=%d, want 1", got-auditBefore)
	}
	t.Log("quick-expense budget in-app row, wallet balance and audit verified; SES omitted per scope")
}
