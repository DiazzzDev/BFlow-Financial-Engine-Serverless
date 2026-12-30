//go:build integration

package maintenance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/jackc/pgx/v5/pgxpool"
)

type accountDeletionCognitoFake struct {
	deleted  []string
	database *pgxpool.Pool
	err      error
}

func (fake *accountDeletionCognitoFake) DeleteUser(ctx context.Context, subject string) error {
	fake.deleted = append(fake.deleted, subject)
	if err := recordAccountDeletionEvent(ctx, fake.database, subject, "cognito"); err != nil {
		return err
	}
	return fake.err
}

type accountDeletionObjectFake struct {
	keys     []string
	database *pgxpool.Pool
	subject  string
	err      error
}

func (fake *accountDeletionObjectFake) Delete(ctx context.Context, key string) error {
	fake.keys = append(fake.keys, key)
	if err := recordAccountDeletionEvent(ctx, fake.database, fake.subject, "s3"); err != nil {
		return err
	}
	return fake.err
}

func TestAccountHardDeletionLocalDatabaseDryRunAndPartialFailure(t *testing.T) {
	t.Cleanup(goroutineleak.Track(t))
	databaseURL := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if databaseURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("local isolated PARITY_WRITE_ADMIN_DATABASE_URL is required")
		}
		t.Skip("set the local isolated account deletion database URL")
	}
	ctx := context.Background()
	database := openPool(t, ctx, databaseURL)
	fixture := seedAccountDeletionFixture(t, ctx, database)
	defer cleanupAccountDeletionFixture(t, ctx, database, fixture)
	if _, err := database.Exec(ctx, `CREATE TABLE IF NOT EXISTS q26_deletion_order_events(id bigserial PRIMARY KEY, subject text NOT NULL, action text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	defer cleanupAccountDeletionOrderTracking(t, ctx, database)
	defer func() {
		if _, err := database.Exec(ctx, `DELETE FROM q26_deletion_order_events WHERE subject=$1`, fixture.subject); err != nil {
			t.Errorf("clean Q26 order events: %v", err)
		}
	}()
	objects := &accountDeletionObjectFake{database: database, subject: fixture.subject}
	cognito := &accountDeletionCognitoFake{database: database}
	service := NewServiceWithAccountDeletion(NewRepository(database, database), objects, cognito)
	handler := NewHandlerWithConfig(service, nil, joblock.New(database), true)

	plan, err := service.PlanAccountDeletion(ctx, fixture.userID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Budgets != 1 || plan.PersonalExpenses != 1 || plan.SharedContributions != 1 || len(plan.ReceiptObjectKeys) != 1 || !plan.ProfilePicturePreserved {
		t.Fatalf("dry-run plan=%+v", plan)
	}
	if err := invokeAccountDeletionJobDefault(handler); err != nil {
		t.Fatal(err)
	}
	assertAccountStillExists(t, ctx, database, fixture)
	planAfterDryRun, err := service.PlanAccountDeletion(ctx, fixture.userID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(planAfterDryRun, plan) {
		t.Fatalf("default dry-run modified account state: before=%+v after=%+v", plan, planAfterDryRun)
	}
	if len(objects.keys) != 0 || len(cognito.deleted) != 0 {
		t.Fatalf("default dry-run made external calls: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}

	objects.err = errors.New("simulated S3 outage")
	if err := invokeAccountDeletionJob(handler, false); err != nil {
		t.Fatal(err)
	}
	assertAccountStillExists(t, ctx, database, fixture)
	if len(objects.keys) != 1 || len(cognito.deleted) != 0 {
		t.Fatalf("S3 failure effects: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}

	objects.err = nil
	cognito.err = errors.New("simulated Cognito outage")
	if err := invokeAccountDeletionJob(handler, false); err != nil {
		t.Fatal(err)
	}
	assertAccountStillExists(t, ctx, database, fixture)
	if len(objects.keys) != 2 || len(cognito.deleted) != 1 {
		t.Fatalf("Cognito failure effects: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}

	cognito.err = nil
	installAccountDeleteFailure(t, ctx, database)
	defer removeAccountDeleteFailure(t, ctx, database)
	if err := invokeAccountDeletionJob(handler, false); err != nil {
		t.Fatal(err)
	}
	assertAccountStillExists(t, ctx, database, fixture)
	if len(objects.keys) != 3 || len(cognito.deleted) != 2 {
		t.Fatalf("database failure effects: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}
	removeAccountDeleteFailure(t, ctx, database)

	if err := invokeAccountDeletionJob(handler, false); err != nil {
		t.Fatal(err)
	}
	assertAccountHardDeleteResult(t, ctx, database, fixture)
	if len(objects.keys) != 4 || len(cognito.deleted) != 3 || cognito.deleted[2] != fixture.subject {
		t.Fatalf("retry effects: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}
	assertAccountDeletionExternalOrder(t, ctx, database, fixture.subject)
	if err := invokeAccountDeletionJob(handler, false); err != nil {
		t.Fatal(err)
	}
	if len(objects.keys) != 4 || len(cognito.deleted) != 3 {
		t.Fatalf("repeated job was not idempotent: S3=%v Cognito=%v", objects.keys, cognito.deleted)
	}
}

func recordAccountDeletionEvent(ctx context.Context, database *pgxpool.Pool, subject, action string) error {
	_, err := database.Exec(ctx, `INSERT INTO q26_deletion_order_events(subject,action) VALUES($1,$2)`, subject, action)
	return err
}

func assertAccountDeletionExternalOrder(t *testing.T, ctx context.Context, database *pgxpool.Pool, subject string) {
	t.Helper()
	rows, err := database.Query(ctx, `SELECT action FROM q26_deletion_order_events WHERE subject=$1 ORDER BY id`, subject)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	actions := make([]string, 0)
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(actions) < 3 || !reflect.DeepEqual(actions[len(actions)-3:], []string{"s3", "cognito", "database"}) {
		t.Fatalf("last hard-delete side effects=%v; want S3, Cognito, final database deletion", actions)
	}
}

func TestAccountDeletionGracePeriodBoundariesAcrossDST(t *testing.T) {
	t.Cleanup(goroutineleak.Track(t))
	databaseURL := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if databaseURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("local isolated PARITY_WRITE_ADMIN_DATABASE_URL is required")
		}
		t.Skip("set the local isolated account deletion database URL")
	}
	ctx := context.Background()
	database := openPool(t, ctx, databaseURL)
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// DST starts between the local request time and this run. The monolith
	// subtracts exactly 30*24 hours from an Instant, not 30 calendar days.
	now := time.Date(2027, time.March, 15, 12, 0, 0, 0, newYork)
	cutoff := accountDeletionCutoff(now)
	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	cases := []struct {
		name        string
		requestedAt time.Time
		wantDue     bool
	}{
		{name: "day-29", requestedAt: now.Add(-29 * 24 * time.Hour)},
		{name: "day-30-exact", requestedAt: now.Add(-30 * 24 * time.Hour)},
		{name: "day-30-plus-one-microsecond", requestedAt: cutoff.Add(-time.Microsecond), wantDue: true},
		{name: "day-31", requestedAt: now.Add(-31 * 24 * time.Hour), wantDue: true},
		{name: "same-cutoff-represented-in-UTC", requestedAt: cutoff.In(time.UTC)},
		{name: "30-local-days-across-spring-forward-is-only-719-hours", requestedAt: time.Date(2027, time.February, 13, 12, 0, 0, 0, newYork)},
	}
	ids := make([]string, 0, len(cases))
	idByName := make(map[string]string, len(cases))
	for _, test := range cases {
		id := insertBoundaryDeletionUser(t, ctx, database, unique+"-"+test.name, test.requestedAt)
		ids = append(ids, id)
		idByName[test.name] = id
	}
	t.Cleanup(func() {
		if _, err := database.Exec(ctx, `DELETE FROM users WHERE id=ANY($1::uuid[])`, ids); err != nil {
			t.Errorf("clean Q26 boundary users: %v", err)
		}
	})
	service := NewServiceWithAccountDeletion(NewRepository(database, database), nil, nil)
	due, err := service.DueAccountDeletions(ctx, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	dueIDs := make(map[string]bool, len(due))
	for _, candidate := range due {
		dueIDs[candidate.UserID] = true
	}
	for _, test := range cases {
		if got := dueIDs[idByName[test.name]]; got != test.wantDue {
			t.Errorf("%s due=%t, want %t (requested_at=%s cutoff=%s)", test.name, got, test.wantDue, test.requestedAt, cutoff)
		}
	}
}

func insertBoundaryDeletionUser(t *testing.T, ctx context.Context, database *pgxpool.Pool, suffix string, requestedAt time.Time) string {
	t.Helper()
	var id string
	err := database.QueryRow(ctx, `INSERT INTO users(id,email,name,name_source,picture_source,language,email_verified,cognito_sub,status,is_system_account,created_at,updated_at,deletion_requested_at,picture_url)
VALUES(gen_random_uuid(),$1,'Q26 boundary','USER','NONE','EN',true,$2,'PENDING_DELETION',false,now(),now(),$3,'') RETURNING id::text`,
		"q26-boundary-"+suffix+"@example.test", "q26-boundary-"+suffix, requestedAt.UTC()).Scan(&id)
	if err != nil {
		t.Fatalf("insert Q26 boundary user: %v", err)
	}
	return id
}

type accountDeletionFixture struct{ userID, memberID, personalWallet, sharedWallet, personalExpense, sharedExpense, fileID, subscriptionID, paymentID, subject, email, objectKey string }

func seedAccountDeletionFixture(t *testing.T, ctx context.Context, database *pgxpool.Pool) accountDeletionFixture {
	t.Helper()
	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	fixture := accountDeletionFixture{subject: "q26-hard-delete-" + unique, email: "q26-hard-delete-" + unique + "@example.test", objectKey: "users/q26-local/receipt.png"}
	insertDeletionUser(t, ctx, database, &fixture.userID, fixture.email, fixture.subject, "S3", "PENDING_DELETION")
	insertDeletionUser(t, ctx, database, &fixture.memberID, "q26-member@example.test", "q26-member-subject", "NONE", "ACTIVE")
	fixture.personalWallet = insertDeletionWallet(t, ctx, database, "Q26 personal")
	fixture.sharedWallet = insertDeletionWallet(t, ctx, database, "Q26 shared")
	insertDeletionMembership(t, ctx, database, fixture.personalWallet, fixture.userID, "OWNER")
	insertDeletionMembership(t, ctx, database, fixture.sharedWallet, fixture.userID, "OWNER")
	insertDeletionMembership(t, ctx, database, fixture.sharedWallet, fixture.memberID, "MEMBER")
	fixture.fileID = insertDeletionStoredFile(t, ctx, database, fixture.userID, fixture.objectKey)
	fixture.personalExpense = insertDeletionExpense(t, ctx, database, fixture.userID, fixture.personalWallet, &fixture.fileID)
	fixture.sharedExpense = insertDeletionExpense(t, ctx, database, fixture.userID, fixture.sharedWallet, nil)
	insertDeletionBudget(t, ctx, database, fixture.userID, fixture.sharedWallet)
	fixture.subscriptionID, fixture.paymentID = insertDeletionBilling(t, ctx, database, fixture.userID)
	return fixture
}

func insertDeletionUser(t *testing.T, ctx context.Context, database *pgxpool.Pool, output *string, email, subject, pictureSource, status string) {
	t.Helper()
	var requestedAt any
	if status == "PENDING_DELETION" {
		requestedAt = time.Now().UTC().Add(-31 * 24 * time.Hour)
	}
	err := database.QueryRow(ctx, `INSERT INTO users(id,email,name,name_source,picture_source,language,email_verified,cognito_sub,status,is_system_account,created_at,updated_at,deletion_requested_at,picture_url)
VALUES(gen_random_uuid(),$1,'Q26 fixture','USER',$2,'EN',true,$3,$4,false,now(),now(),$5,'https://app.example.test/avatar') RETURNING id::text`, email, pictureSource, subject, status, requestedAt).Scan(output)
	if err != nil {
		t.Fatalf("insert local account fixture: %v", err)
	}
}

func insertDeletionWallet(t *testing.T, ctx context.Context, database *pgxpool.Pool, name string) string {
	t.Helper()
	var id string
	err := database.QueryRow(ctx, `INSERT INTO wallets(id,name,description,currency,balance,initial_value,created_at,updated_at,version) VALUES(gen_random_uuid(),$1,'Q26 local fixture','USD',10,10,now(),now(),0) RETURNING id::text`, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert local wallet fixture: %v", err)
	}
	return id
}

func insertDeletionMembership(t *testing.T, ctx context.Context, database *pgxpool.Pool, walletID, userID, role string) {
	t.Helper()
	_, err := database.Exec(ctx, `INSERT INTO wallet_users(id,wallet_id,user_id,role,created_at,is_default) VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3,now(),false)`, walletID, userID, role)
	if err != nil {
		t.Fatalf("insert local wallet membership: %v", err)
	}
}

func insertDeletionStoredFile(t *testing.T, ctx context.Context, database *pgxpool.Pool, userID, objectKey string) string {
	t.Helper()
	var id string
	err := database.QueryRow(ctx, `INSERT INTO stored_files(id,user_id,object_key,original_filename,content_type,size_bytes,status,created_at,updated_at) VALUES(gen_random_uuid(),$1::uuid,$2,'q26-receipt.png','image/png',8,'UPLOADED',now(),now()) RETURNING id::text`, userID, objectKey).Scan(&id)
	if err != nil {
		t.Fatalf("insert local receipt file fixture: %v", err)
	}
	return id
}

func insertDeletionExpense(t *testing.T, ctx context.Context, database *pgxpool.Pool, userID, walletID string, fileID *string) string {
	t.Helper()
	var id string
	var receiptID any
	if fileID != nil {
		receiptID = *fileID
	}
	err := database.QueryRow(ctx, `INSERT INTO expenses(id,title,amount,date,wallet_id,user_id,source,created_at,edit_count,categorization_changes,auto_generated,recurring,is_default,receipt_file_id)
VALUES(gen_random_uuid(),'Q26 fixture',12.50,CURRENT_DATE,$1::uuid,$2::uuid,'manual',now(),0,0,false,false,false,$3::uuid) RETURNING id::text`, walletID, userID, receiptID).Scan(&id)
	if err != nil {
		t.Fatalf("insert local expense fixture: %v", err)
	}
	return id
}

func insertDeletionBudget(t *testing.T, ctx context.Context, database *pgxpool.Pool, userID, walletID string) {
	t.Helper()
	_, err := database.Exec(ctx, `INSERT INTO budgets(id,wallet_id,user_id,period,amount,currency,threshold_warning,threshold_critical,start_date,scope,last_alert_status,created_at,updated_at)
VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'MONTHLY',50,'USD',80,90,CURRENT_DATE,'WALLET','OK',now(),now())`, walletID, userID)
	if err != nil {
		t.Fatalf("insert local budget fixture: %v", err)
	}
}

func insertDeletionBilling(t *testing.T, ctx context.Context, database *pgxpool.Pool, userID string) (string, string) {
	t.Helper()
	var planID, subID, paymentID string
	if err := database.QueryRow(ctx, `SELECT id::text FROM plans WHERE code='PARITY_PLAN'`).Scan(&planID); err != nil {
		t.Fatalf("load isolated plan fixture: %v", err)
	}
	if err := database.QueryRow(ctx, `INSERT INTO subscriptions(id,user_id,plan_id,status,billing_amount,starts_at,ends_at,next_billing_at,auto_renew,created_at,updated_at,provider,provider_customer_id,provider_subscription_id,provider_product_id,trial_ends_at,current_period_end,cancel_at_period_end,provider_event_at,checkout_reference,checkout_url,reminder_sent_at)
VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'ACTIVE',12.50,now(),NULL,NULL,false,now(),now(),'polar',NULL,$3,NULL,NULL,NULL,false,NULL,NULL,NULL,NULL) RETURNING id::text`, userID, planID, "q26-fixture-sub-"+userID).Scan(&subID); err != nil {
		t.Fatalf("insert local subscription fixture: %v", err)
	}
	if err := database.QueryRow(ctx, `INSERT INTO payments(id,user_id,subscription_id,amount,currency,provider,provider_payment_id,reference,idempotency_key,status,created_at,updated_at)
VALUES(gen_random_uuid(),$1::uuid,$2::uuid,12.50,'USD','polar',$3,$4,gen_random_uuid(),'SUCCEEDED',now(),now()) RETURNING id::text`, userID, subID, "q26-payment-"+userID, "q26-reference-"+userID).Scan(&paymentID); err != nil {
		t.Fatalf("insert local payment fixture: %v", err)
	}
	return subID, paymentID
}

func invokeAccountDeletionJob(handler *Handler, dryRun bool) error {
	detail, err := json.Marshal(map[string]any{"job": "account-hard-deletion", "dryRun": dryRun})
	if err != nil {
		return err
	}
	return handler.Handle(context.Background(), events.CloudWatchEvent{Detail: detail})
}

func invokeAccountDeletionJobDefault(handler *Handler) error {
	detail, err := json.Marshal(map[string]any{"job": "account-hard-deletion"})
	if err != nil {
		return err
	}
	return handler.Handle(context.Background(), events.CloudWatchEvent{Detail: detail})
}

func assertAccountStillExists(t *testing.T, ctx context.Context, database *pgxpool.Pool, fixture accountDeletionFixture) {
	t.Helper()
	var count int
	if err := database.QueryRow(ctx, `SELECT count(*) FROM users WHERE id=$1::uuid AND status='PENDING_DELETION'`, fixture.userID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("user after Cognito failure count=%d err=%v", count, err)
	}
	if err := database.QueryRow(ctx, `SELECT count(*) FROM expenses WHERE id=$1::uuid`, fixture.personalExpense).Scan(&count); err != nil || count != 1 {
		t.Fatalf("personal expense after rollback count=%d err=%v", count, err)
	}
}

func assertAccountHardDeleteResult(t *testing.T, ctx context.Context, database *pgxpool.Pool, fixture accountDeletionFixture) {
	t.Helper()
	expectedBillingEmail := fixture.email
	var exists bool
	if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1::uuid)`, fixture.userID).Scan(&exists); err != nil || exists {
		t.Fatalf("deleted user remains=%t err=%v", exists, err)
	}
	if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wallets WHERE id=$1::uuid)`, fixture.personalWallet).Scan(&exists); err != nil || exists {
		t.Fatalf("personal wallet remains=%t err=%v", exists, err)
	}
	if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wallets WHERE id=$1::uuid)`, fixture.sharedWallet).Scan(&exists); err != nil || !exists {
		t.Fatalf("shared wallet remains=%t err=%v", exists, err)
	}
	if err := database.QueryRow(ctx, `SELECT user_id::text FROM expenses WHERE id=$1::uuid`, fixture.sharedExpense).Scan(&fixture.userID); err != nil || fixture.userID != accountDeletionGhostID {
		t.Fatalf("shared contribution owner=%s err=%v", fixture.userID, err)
	}
	var billingOwner, billingEmail string
	if err := database.QueryRow(ctx, `SELECT user_id::text,billing_email FROM subscriptions WHERE id=$1::uuid`, fixture.subscriptionID).Scan(&billingOwner, &billingEmail); err != nil || billingOwner != accountDeletionGhostID || billingEmail != expectedBillingEmail {
		t.Fatalf("billing snapshot user=%s email=%s want=%s err=%v", billingOwner, billingEmail, expectedBillingEmail, err)
	}
	if err := database.QueryRow(ctx, `SELECT user_id::text,billing_email FROM payments WHERE id=$1::uuid`, fixture.paymentID).Scan(&billingOwner, &billingEmail); err != nil || billingOwner != accountDeletionGhostID || billingEmail != expectedBillingEmail {
		t.Fatalf("payment snapshot user=%s email=%s want=%s err=%v", billingOwner, billingEmail, expectedBillingEmail, err)
	}
}

func installAccountDeleteFailure(t *testing.T, ctx context.Context, database *pgxpool.Pool) {
	t.Helper()
	_, err := database.Exec(ctx, `CREATE OR REPLACE FUNCTION q26_fail_account_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.cognito_sub LIKE 'q26-hard-delete-%' THEN RAISE EXCEPTION 'simulated final database failure'; END IF;
  RETURN OLD;
END $$`)
	if err != nil {
		t.Fatalf("create Q26 failure trigger function: %v", err)
	}
	_, err = database.Exec(ctx, `CREATE TRIGGER q26_fail_account_delete BEFORE DELETE ON users
FOR EACH ROW EXECUTE FUNCTION q26_fail_account_delete()`)
	if err != nil {
		t.Fatalf("create Q26 failure trigger: %v", err)
	}
	_, err = database.Exec(ctx, `CREATE OR REPLACE FUNCTION q26_record_account_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO q26_deletion_order_events(subject,action) VALUES(OLD.cognito_sub,'database');
  RETURN OLD;
END $$`)
	if err != nil {
		t.Fatalf("create Q26 deletion-order trigger function: %v", err)
	}
	_, err = database.Exec(ctx, `CREATE TRIGGER q26_record_account_delete AFTER DELETE ON users
FOR EACH ROW EXECUTE FUNCTION q26_record_account_delete()`)
	if err != nil {
		t.Fatalf("create Q26 deletion-order trigger: %v", err)
	}
}

func removeAccountDeleteFailure(t *testing.T, ctx context.Context, database *pgxpool.Pool) {
	t.Helper()
	if _, err := database.Exec(ctx, `DROP TRIGGER IF EXISTS q26_fail_account_delete ON users`); err != nil {
		t.Errorf("drop Q26 failure trigger: %v", err)
	}
	if _, err := database.Exec(ctx, `DROP FUNCTION IF EXISTS q26_fail_account_delete()`); err != nil {
		t.Errorf("drop Q26 failure trigger function: %v", err)
	}
}

func cleanupAccountDeletionOrderTracking(t *testing.T, ctx context.Context, database *pgxpool.Pool) {
	t.Helper()
	if _, err := database.Exec(ctx, `DROP TRIGGER IF EXISTS q26_record_account_delete ON users`); err != nil {
		t.Errorf("drop Q26 deletion-order trigger: %v", err)
	}
	if _, err := database.Exec(ctx, `DROP FUNCTION IF EXISTS q26_record_account_delete()`); err != nil {
		t.Errorf("drop Q26 deletion-order trigger function: %v", err)
	}
	if _, err := database.Exec(ctx, `DROP TABLE IF EXISTS q26_deletion_order_events`); err != nil {
		t.Errorf("drop Q26 deletion-order events: %v", err)
	}
}

func cleanupAccountDeletionFixture(t *testing.T, ctx context.Context, database *pgxpool.Pool, fixture accountDeletionFixture) {
	t.Helper()
	for _, cleanup := range []struct {
		query string
		args  []any
	}{
		{`DELETE FROM payments WHERE id=$1::uuid`, []any{fixture.paymentID}},
		{`DELETE FROM subscriptions WHERE id=$1::uuid`, []any{fixture.subscriptionID}},
		{`DELETE FROM budgets WHERE user_id=$1::uuid`, []any{fixture.userID}},
		{`DELETE FROM expenses WHERE user_id=$1::uuid OR id IN ($2::uuid,$3::uuid)`, []any{fixture.userID, fixture.personalExpense, fixture.sharedExpense}},
		{`DELETE FROM stored_files WHERE object_key=$1`, []any{fixture.objectKey}},
		{`DELETE FROM wallet_users WHERE user_id IN ($1::uuid,$2::uuid) OR wallet_id=ANY($3::uuid[])`, []any{fixture.userID, fixture.memberID, []string{fixture.personalWallet, fixture.sharedWallet}}},
		{`DELETE FROM wallets WHERE id=ANY($1::uuid[])`, []any{[]string{fixture.personalWallet, fixture.sharedWallet}}},
		{`DELETE FROM users WHERE id IN ($1::uuid,$2::uuid)`, []any{fixture.userID, fixture.memberID}},
	} {
		if _, err := database.Exec(ctx, cleanup.query, cleanup.args...); err != nil {
			t.Errorf("cleanup Q26 local fixture (%s): %v", cleanup.query, err)
		}
	}
}
