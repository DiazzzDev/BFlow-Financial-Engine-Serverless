package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/jackc/pgx/v5/pgxpool"
)

func financialWriteEvent(token, route, path, method string, params map[string]string, body []byte, key string) events.APIGatewayV2HTTPRequest {
	return financialWriteEventForSubject(token, "parity-owner", route, path, method, params, body, key)
}

func financialWriteEventForSubject(token, subject, route, path, method string, params map[string]string, body []byte, key string) events.APIGatewayV2HTTPRequest {
	event := writeEvent(token, subject, method, route, path, params, body)
	if key != "" {
		event.Headers["idempotency-key"] = key
	}
	return event
}

func businessDate(t *testing.T) string {
	t.Helper()
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		t.Fatal(err)
	}
	return time.Now().In(location).Format("2006-01-02")
}

func walletBalance(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var balance string
	if err := pool.QueryRow(ctx, "SELECT balance::text FROM wallets WHERE id=$1::uuid", writeParityWallet).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}

func expectedBalance(start, delta string) string {
	// This helper is only used with fixture balances ending in .00 and small fixed amounts.
	var first, second float64
	_, _ = fmt.Sscan(start, &first)
	_, _ = fmt.Sscan(delta, &second)
	return fmt.Sprintf("%.2f", first+second)
}

type transactionState struct {
	Title, Amount, Date, WalletID, CategoryID, Source string
	Recurring                                         bool
}

func assertTransactionRowsEqual(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoID string, goDB *pgxpool.Pool, goID, table string) {
	t.Helper()
	left, right := transactionRow(t, ctx, mono, monoID, table), transactionRow(t, ctx, goDB, goID, table)
	if left != right {
		t.Fatalf("%s rows differ: monolith=%+v Go=%+v", table, left, right)
	}
}

func transactionRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, table string) transactionState {
	t.Helper()
	var row transactionState
	err := pool.QueryRow(ctx, "SELECT title,amount::text,date::text,wallet_id::text,COALESCE(category_id::text,''),source,recurring FROM "+table+" WHERE id=$1::uuid", id).
		Scan(&row.Title, &row.Amount, &row.Date, &row.WalletID, &row.CategoryID, &row.Source, &row.Recurring)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func assertWalletChange(t *testing.T, ctx context.Context, mono, goDB *pgxpool.Pool, startBalance, delta string) {
	t.Helper()
	want := expectedBalance(startBalance, delta)
	if left, right := walletBalance(t, ctx, mono), walletBalance(t, ctx, goDB); left != right || left != want {
		t.Fatalf("wallet balance monolith/Go=%s/%s, want %s", left, right, want)
	}
}

func cleanupQ12(t *testing.T, ctx context.Context, pool *pgxpool.Pool, prefix string) {
	t.Helper()
	for _, table := range []string{"expenses", "incomes"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE title LIKE $1", prefix+"%"); err != nil {
			t.Errorf("cleanup Q12 %s: %v", table, err)
		}
	}
	if _, err := pool.Exec(ctx, "DELETE FROM recurring_transactions WHERE title LIKE $1", prefix+"%"); err != nil {
		t.Errorf("cleanup Q12 recurring transactions: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE wallets SET balance=1425.00,version=0 WHERE id=$1::uuid", writeParityWallet); err != nil {
		t.Errorf("reset Q12 wallet: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM audit_records WHERE user_id=$1::uuid AND path IN ('/api/v1/incomes','/api/v1/expenses')", writeParityUser); err != nil {
		t.Errorf("cleanup Q12 audit rows: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE idempotency_key LIKE $1", prefix+"%"); err != nil {
		t.Errorf("cleanup Q12 idempotency keys: %v", err)
	}
}

type recurringState struct {
	Type, Title, Amount, Frequency, NextDate, StartDate, WalletID, CategoryID, UserID string
	Interval                                                                          int
	Active                                                                            bool
}

func transactionRecurringID(t *testing.T, ctx context.Context, pool *pgxpool.Pool, transactionID, table string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(ctx, "SELECT recurring_transaction_id::text FROM "+table+" WHERE id=$1::uuid", transactionID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func assertRecurringRowsEqual(t *testing.T, ctx context.Context, mono *pgxpool.Pool, monoID string, goDB *pgxpool.Pool, goID string) {
	t.Helper()
	read := func(pool *pgxpool.Pool, id string) recurringState {
		var row recurringState
		err := pool.QueryRow(ctx, `SELECT type,title,amount::text,frequency,interval_value,next_execution_date::text,start_date::text,active,
			 wallet_id::text,COALESCE(category_id::text,''),user_id::text FROM recurring_transactions WHERE id=$1::uuid`, id).
			Scan(&row.Type, &row.Title, &row.Amount, &row.Frequency, &row.Interval, &row.NextDate, &row.StartDate, &row.Active, &row.WalletID, &row.CategoryID, &row.UserID)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	left, right := read(mono, monoID), read(goDB, goID)
	if left != right {
		t.Fatalf("recurring rows differ: monolith=%+v Go=%+v", left, right)
	}
}

func installBudgetFailureTrigger(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	removeBudgetFailureTrigger(t, ctx, pool)
	_, err := pool.Exec(ctx, `CREATE FUNCTION parity_fail_budget_alert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.title='Budget exceeded' THEN RAISE EXCEPTION 'parity forced budget alert failure'; END IF; RETURN NEW; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER parity_fail_budget_alert BEFORE INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION parity_fail_budget_alert()`); err != nil {
		t.Fatal(err)
	}
}

func removeBudgetFailureTrigger(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "DROP TRIGGER IF EXISTS parity_fail_budget_alert ON notifications"); err != nil {
		t.Errorf("drop parity failure trigger: %v", err)
	}
	if _, err := pool.Exec(ctx, "DROP FUNCTION IF EXISTS parity_fail_budget_alert()"); err != nil {
		t.Errorf("drop parity failure function: %v", err)
	}
}
