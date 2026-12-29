package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/recurring"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRecurringWorkerWritesOnceAcrossConcurrentRuns(t *testing.T) {
	defer goroutineleak.Track(t)()
	ctx := context.Background()
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated Go and admin database URLs are required for recurring integration tests")
	}
	app := openWriteParityPool(t, ctx, config.goDB)
	admin := openWriteParityAdminPool(t, ctx, config)
	date := recurringToday(t)
	prefix := fmt.Sprintf("q16-success-%d", time.Now().UnixNano())
	startBalance, startVersion := recurringBalance(t, ctx, app)
	firstID := insertScheduled(t, ctx, admin, prefix+"-income", "INCOME", "00000000-0000-4000-8000-000000000302", writeParityUser, date, "7.25", 2)
	secondID := insertScheduled(t, ctx, admin, prefix+"-expense", "EXPENSE", "00000000-0000-4000-8000-000000000301", writeParityUser, date, "3.10", 0)
	t.Cleanup(func() { cleanupRecurring(t, ctx, admin, prefix, startBalance, startVersion) })

	writer := transactions.NewWriteService(transactions.NewWriteRepository(app, app))
	creator := testTransactionCreator{writer: writer}
	service := recurring.NewService(recurring.NewRepository(app, app), creator, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var group sync.WaitGroup
	start := make(chan struct{})
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			if err := service.Run(ctx, date); err != nil {
				t.Errorf("Run() error = %v", err)
			}
		}()
	}
	close(start)
	group.Wait()

	assertScheduledMovement(t, ctx, app, "incomes", prefix+"-income", "7.25", date)
	assertScheduledMovement(t, ctx, app, "expenses", prefix+"-expense", "3.10", date)
	assertRecurringAdvanced(t, ctx, app, firstID, date)
	assertRecurringAdvanced(t, ctx, app, secondID, date)
	var balance string
	if err := app.QueryRow(ctx, "SELECT balance::text FROM wallets WHERE id=$1::uuid", writeParityWallet).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if balance != addRecurringDelta(startBalance, "4.15") {
		t.Fatalf("wallet balance = %s, want %s", balance, addRecurringDelta(startBalance, "4.15"))
	}
}

func TestRecurringWorkerRecordsAndStopsAfterThreeFailures(t *testing.T) {
	ctx := context.Background()
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated Go and admin database URLs are required for recurring integration tests")
	}
	app := openWriteParityPool(t, ctx, config.goDB)
	admin := openWriteParityAdminPool(t, ctx, config)
	date := recurringToday(t)
	prefix := fmt.Sprintf("q16-failure-%d", time.Now().UnixNano())
	startBalance, startVersion := recurringBalance(t, ctx, app)
	id := insertScheduled(t, ctx, admin, prefix+"-inactive", "INCOME", "00000000-0000-4000-8000-000000000302", "00000000-0000-4000-8000-000000000104", date, "2.00", 0)
	t.Cleanup(func() { cleanupRecurring(t, ctx, admin, prefix, startBalance, startVersion) })
	service := recurring.NewService(recurring.NewRepository(app, app), testTransactionCreator{
		writer: transactions.NewWriteService(transactions.NewWriteRepository(app, app)),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for attempt := 1; attempt <= 3; attempt++ {
		if err := service.Run(ctx, date); err != nil {
			t.Fatalf("Run() attempt %d error = %v", attempt, err)
		}
	}
	var attempts int
	var active bool
	var reason string
	if err := app.QueryRow(ctx, `SELECT failed_attempts,active,last_failure_reason
		FROM recurring_transactions WHERE id=$1::uuid`, id).Scan(&attempts, &active, &reason); err != nil {
		t.Fatal(err)
	}
	if attempts != 3 || active || reason != "La cuenta del usuario no está activa." {
		t.Fatalf("failure state attempts=%d active=%v reason-runes=%d", attempts, active, len([]rune(reason)))
	}
	var movements int
	if err := app.QueryRow(ctx, "SELECT count(*) FROM incomes WHERE title=$1", prefix+"-inactive").Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if movements != 0 {
		t.Fatalf("failed recurrence created %d income movements", movements)
	}
}

func TestRecurringWorkerRollsBackMovementWhenScheduleAdvanceFails(t *testing.T) {
	ctx := context.Background()
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated Go and admin database URLs are required for recurring integration tests")
	}
	app := openWriteParityPool(t, ctx, config.goDB)
	admin := openWriteParityAdminPool(t, ctx, config)
	date := recurringToday(t)
	prefix := fmt.Sprintf("q16-atomicity-%d", time.Now().UnixNano())
	startBalance, startVersion := recurringBalance(t, ctx, app)
	id := insertScheduled(t, ctx, admin, prefix+"-income", "INCOME", "00000000-0000-4000-8000-000000000302", writeParityUser, date, "9.00", 0)
	t.Cleanup(func() { cleanupRecurring(t, ctx, admin, prefix, startBalance, startVersion) })
	installRecurringAdvanceFailure(t, ctx, admin)
	t.Cleanup(func() { removeRecurringAdvanceFailure(t, ctx, admin) })
	service := recurring.NewService(recurring.NewRepository(app, app), testTransactionCreator{
		writer: transactions.NewWriteService(transactions.NewWriteRepository(app, app)),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := service.Run(ctx, date); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var movements int
	if err := app.QueryRow(ctx, "SELECT count(*) FROM incomes WHERE title=$1", prefix+"-income").Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if movements != 0 {
		t.Fatalf("advance failure left %d income movements", movements)
	}
	if balance, _ := recurringBalance(t, ctx, app); balance != startBalance {
		t.Fatalf("balance after rolled back recurring write = %s, want %s", balance, startBalance)
	}
	var attempts int
	var nextDate string
	if err := app.QueryRow(ctx, "SELECT failed_attempts,next_execution_date::text FROM recurring_transactions WHERE id=$1::uuid", id).Scan(&attempts, &nextDate); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || nextDate != date.Format("2006-01-02") {
		t.Fatalf("rollback state attempts=%d next=%s", attempts, nextDate)
	}
}

type testTransactionCreator struct {
	writer transactions.WriteService
}

func (creator testTransactionCreator) Create(ctx context.Context, tx idempotency.Transaction, item recurring.Scheduled, today time.Time) error {
	input := transactions.WriteInput{
		Title: item.Title, Description: item.Description, Amount: item.Amount,
		Date: today.Format("2006-01-02"), WalletID: item.WalletID,
		CategoryID: item.CategoryID, Source: "recurring", Language: item.Language,
		Recurring: true,
	}
	_, err := creator.writer.Create(ctx, tx, item.UserID, input, strings.ToLower(item.Type))
	return err
}

func recurringToday(t *testing.T) time.Time {
	t.Helper()
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		t.Fatal(err)
	}
	year, month, day := time.Now().In(location).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, location)
}

func insertScheduled(t *testing.T, ctx context.Context, admin *pgxpool.Pool, title, kind, categoryID, userID string, date time.Time, amount string, failed int) string {
	t.Helper()
	var id string
	err := admin.QueryRow(ctx, `INSERT INTO recurring_transactions(id,type,title,amount,frequency,interval_value,
		next_execution_date,start_date,active,wallet_id,category_id,user_id,failed_attempts,last_failure_reason,last_failure_at)
		VALUES(gen_random_uuid(),$1,$2,$3::numeric,'DAILY',1,$4::date,$4::date,true,
		$5::uuid,$6::uuid,$7::uuid,$8,'previous failure','2020-01-01 00:00:00') RETURNING id::text`,
		kind, title, amount, date, writeParityWallet, categoryID, userID, failed).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func recurringBalance(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (string, int64) {
	t.Helper()
	var balance string
	var version int64
	if err := pool.QueryRow(ctx, "SELECT balance::text,version FROM wallets WHERE id=$1::uuid", writeParityWallet).Scan(&balance, &version); err != nil {
		t.Fatal(err)
	}
	return balance, version
}

func assertScheduledMovement(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table, title, amount string, date time.Time) {
	t.Helper()
	var count int
	var gotAmount, gotDate, source string
	var autoGenerated, isRecurring bool
	var recurrenceID *string
	err := pool.QueryRow(ctx, `SELECT count(*),COALESCE(max(amount)::text,''),COALESCE(max(date)::text,''),
		COALESCE(max(source),''),COALESCE(bool_or(auto_generated),false),COALESCE(bool_or(recurring),false),
		max(recurring_transaction_id::text) FROM `+table+` WHERE title=$1`, title).
		Scan(&count, &gotAmount, &gotDate, &source, &autoGenerated, &isRecurring, &recurrenceID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || gotAmount != amount || gotDate != date.Format("2006-01-02") || source != "recurring" || !autoGenerated || !isRecurring || recurrenceID != nil {
		t.Fatalf("scheduled %s row count=%d amount=%s date=%s source=%s generated=%v recurring=%v link=%v", table, count, gotAmount, gotDate, source, autoGenerated, isRecurring, recurrenceID)
	}
}

func assertRecurringAdvanced(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string, today time.Time) {
	t.Helper()
	var nextDate string
	var active bool
	var attempts int
	var reason *string
	var lastFailureAt time.Time
	err := pool.QueryRow(ctx, `SELECT next_execution_date::text,active,failed_attempts,last_failure_reason,last_failure_at
		FROM recurring_transactions WHERE id=$1::uuid`, id).Scan(&nextDate, &active, &attempts, &reason, &lastFailureAt)
	if err != nil {
		t.Fatal(err)
	}
	if nextDate != today.AddDate(0, 0, 1).Format("2006-01-02") || !active || attempts != 0 || reason != nil || !lastFailureAt.Equal(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("success state next=%s active=%v failures=%d reason=%v failureAt=%s", nextDate, active, attempts, reason, lastFailureAt)
	}
}

func addRecurringDelta(balance, delta string) string {
	var first, second float64
	_, _ = fmt.Sscan(balance, &first)
	_, _ = fmt.Sscan(delta, &second)
	return fmt.Sprintf("%.2f", first+second)
}

func cleanupRecurring(t *testing.T, ctx context.Context, admin *pgxpool.Pool, prefix, balance string, version int64) {
	t.Helper()
	for _, table := range []string{"expenses", "incomes", "recurring_transactions"} {
		if _, err := admin.Exec(ctx, "DELETE FROM "+table+" WHERE title LIKE $1", prefix+"%"); err != nil {
			t.Errorf("cleanup recurring %s: %v", table, err)
		}
	}
	if _, err := admin.Exec(ctx, "UPDATE wallets SET balance=$2::numeric,version=$3 WHERE id=$1::uuid", writeParityWallet, balance, version); err != nil {
		t.Errorf("restore recurring test wallet: %v", err)
	}
}

func installRecurringAdvanceFailure(t *testing.T, ctx context.Context, admin *pgxpool.Pool) {
	t.Helper()
	removeRecurringAdvanceFailure(t, ctx, admin)
	_, err := admin.Exec(ctx, `CREATE FUNCTION parity_fail_recurring_advance() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.title LIKE 'q16-atomicity-%' AND NEW.next_execution_date IS DISTINCT FROM OLD.next_execution_date THEN
				RAISE EXCEPTION 'forced recurring advance failure';
			END IF;
			RETURN NEW;
		END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `CREATE TRIGGER parity_fail_recurring_advance BEFORE UPDATE ON recurring_transactions
		FOR EACH ROW EXECUTE FUNCTION parity_fail_recurring_advance()`); err != nil {
		t.Fatal(err)
	}
}

func removeRecurringAdvanceFailure(t *testing.T, ctx context.Context, admin *pgxpool.Pool) {
	t.Helper()
	if _, err := admin.Exec(ctx, "DROP TRIGGER IF EXISTS parity_fail_recurring_advance ON recurring_transactions"); err != nil {
		t.Errorf("drop recurring failure trigger: %v", err)
	}
	if _, err := admin.Exec(ctx, "DROP FUNCTION IF EXISTS parity_fail_recurring_advance()"); err != nil {
		t.Errorf("drop recurring failure function: %v", err)
	}
}
