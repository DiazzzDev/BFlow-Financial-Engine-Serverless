//go:build integration

package parity

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	"github.com/diazzzdev/bflow-serverless/internal/polar"
	"github.com/diazzzdev/bflow-serverless/internal/subscriptions"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	q23PlanID                = "00000000-0000-4000-8000-000000001102"
	q23UserID                = "00000000-0000-4000-8000-000000000108"
	q23OverdueUserID         = "00000000-0000-4000-8000-000000000109"
	q23PendingUserID         = "00000000-0000-4000-8000-000000000110"
	q23WebhookUserID         = "00000000-0000-4000-8000-000000000111"
	q23ActiveSubscriptionID  = "00000000-0000-4000-8000-000000001108"
	q23DuplicatePendingID    = "00000000-0000-4000-8000-000000001109"
	q23OverdueSubscriptionID = "00000000-0000-4000-8000-000000001110"
	q23StalePendingID        = "00000000-0000-4000-8000-000000001111"
	q23WebhookSubscriptionID = "00000000-0000-4000-8000-000000001112"
)

func TestSubscriptionsAndJobsMatchMonolith(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDBURL, goDBURL, goAdminURL := os.Getenv("PARITY_DATABASE_URL"), os.Getenv("PARITY_WRITE_DATABASE_URL"), os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	probeURL, sesStubURL, polarSecret := os.Getenv("MONOLITH_MAINTENANCE_PROBE_URL"), os.Getenv("PARITY_SES_STUB_URL"), os.Getenv("PARITY_POLAR_WEBHOOK_SECRET")
	if monolithURL == "" || monolithDBURL == "" || goDBURL == "" || goAdminURL == "" || probeURL == "" || sesStubURL == "" || polarSecret == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("isolated subscription parity URLs are required")
		}
		t.Skip("set isolated subscription parity URLs")
	}
	assertRecurringParityDatabase(t, monolithDBURL, "bflow_read_test", "db")
	assertRecurringParityDatabase(t, goDBURL, "bflow_go_rw", "db-go")
	assertRecurringParityDatabase(t, goAdminURL, "bflow_read_test", "db-go")
	if issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("PARITY_ISSUER_URI, PARITY_CLIENT_ID, and PARITY_PRIVATE_KEY_PATH are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated signing key: %v", err)
	}
	ctx := context.Background()
	monolithDB := recurringParityPool(t, ctx, monolithDBURL)
	goDB := recurringParityPool(t, ctx, goDBURL)
	goAdmin := recurringParityPool(t, ctx, goAdminURL)
	now := time.Now().UTC().Truncate(time.Second)
	runID := fmt.Sprintf("%d", now.UnixNano())
	ownerSubject, outsiderSubject := "parity-q23-subscriptions-"+runID, "parity-outsider-q23-"+runID
	seedQ23SubscriptionData(t, ctx, monolithDB, now, runID)
	seedQ23SubscriptionData(t, ctx, goAdmin, now, runID)
	t.Cleanup(func() { restoreQ23Subjects(t, ctx, monolithDB, goAdmin) })
	provider := &q23FakeProvider{}
	handler := subscriptions.NewHandler(subscriptions.NewService(subscriptions.NewRepository(goDB), provider), goDB, nil)
	httpClient := &http.Client{Timeout: 20 * time.Second}

	for _, request := range []struct{ method, path, body, subject string }{
		{http.MethodGet, "/api/v1/subscriptions", "", ownerSubject},
		{http.MethodGet, "/api/v1/subscriptions/current", "", ownerSubject},
		{http.MethodPost, "/api/v1/subscriptions/checkout", fmt.Sprintf(`{"planId":%q}`, q23PlanID), ownerSubject},
		{http.MethodPost, "/api/v1/subscriptions/portal", "{}", ownerSubject},
		{http.MethodPatch, "/api/v1/subscriptions/" + q23ActiveSubscriptionID + "/cancel", "", outsiderSubject},
		{http.MethodPatch, "/api/v1/subscriptions/00000000-0000-4000-8000-000000009999/cancel", "", ownerSubject},
		{http.MethodPost, "/api/v1/subscriptions/checkout", `{"planId":"00000000-0000-4000-8000-000000009999"}`, ownerSubject},
	} {
		result := invokeSubscriptionBoth(t, ctx, httpClient, monolithURL, handler, privateKey, issuer, clientID, request.method, request.path, request.body, request.subject)
		assertSubscriptionHTTPParity(t, result)
	}
	if provider.checkoutCalls != 0 || provider.portalCalls != 0 || provider.cancelCalls != 0 {
		t.Fatalf("parity called the external Polar provider: %+v", provider)
	}
	assertPolarWebhookParity(t, ctx, httpClient, monolithURL, monolithDB, goDB, polarSecret, now)

	probe(t, httpClient, probeURL+"/flag-overdue-subscriptions")
	goJobs := subscriptions.NewJobHandler(subscriptions.NewJobsRepository(goDB), &q23Queue{}, joblock.New(goDB), nil)
	runSubscriptionJob(t, ctx, goJobs, "flag-overdue-subscriptions")
	assertSubscriptionStatusEqual(t, ctx, monolithDB, goAdmin, q23OverdueSubscriptionID, "EXPIRED")

	probe(t, httpClient, probeURL+"/reconcile-pending-subscriptions")
	runSubscriptionJob(t, ctx, goJobs, "reconcile-pending-subscriptions")
	assertSubscriptionStatusEqual(t, ctx, monolithDB, goAdmin, q23StalePendingID, "EXPIRED")

	beforeSES := sesSent(t, httpClient, sesStubURL)
	probe(t, httpClient, probeURL+"/send-renewal-reminders")
	queue := &q23Queue{}
	goJobs = subscriptions.NewJobHandler(subscriptions.NewJobsRepository(goDB), queue, joblock.New(goDB), nil)
	runSubscriptionJob(t, ctx, goJobs, "send-renewal-reminders")
	if len(queue.messages) != 1 {
		t.Fatalf("renewal fan-out messages=%d, want one: %+v", len(queue.messages), queue.messages)
	}
	mailer := &q23Mailer{}
	worker := subscriptions.NewReminderWorker(subscriptions.NewReminderWorkerRepository(goDB), provider, mailer, q23Notifier{}, nil)
	if err := worker.Process(ctx, queue.messages[0]); err != nil {
		t.Fatalf("process isolated reminder: %v", err)
	}
	if mailer.calls != 1 || mailer.last.To != "q23-monthly@example.test" {
		t.Fatalf("renewal mailer calls=%d email=%+v", mailer.calls, mailer.last)
	}
	if afterSES := sesSent(t, httpClient, sesStubURL); afterSES != beforeSES+1 {
		t.Fatalf("isolated monolith SES sends=%d, before=%d, want one send", afterSES, beforeSES)
	}
	assertReminderRowsEqual(t, ctx, monolithDB, goAdmin)
}

func restoreQ23Subjects(t *testing.T, ctx context.Context, pools ...*pgxpool.Pool) {
	t.Helper()
	for _, pool := range pools {
		for _, user := range []struct{ id, subject string }{
			{q23UserID, "parity-q23-subscriptions"},
			{q23OverdueUserID, "parity-q23-overdue"},
			{q23PendingUserID, "parity-q23-pending"},
			{q23WebhookUserID, "parity-q23-webhook"},
		} {
			if _, err := pool.Exec(ctx, `UPDATE users SET cognito_sub=$1 WHERE id=$2::uuid`, user.subject, user.id); err != nil {
				t.Errorf("restore Q23 test user subject %s: %v", user.id, err)
			}
		}
	}
}

type q23FakeProvider struct{ checkoutCalls, portalCalls, cancelCalls int }

func (provider *q23FakeProvider) CreateCheckout(context.Context, subscriptions.User, subscriptions.Plan) (subscriptions.Checkout, error) {
	provider.checkoutCalls++
	return subscriptions.Checkout{}, fmt.Errorf("unexpected Polar call during isolated parity")
}
func (provider *q23FakeProvider) CreatePortal(context.Context, string) (string, error) {
	provider.portalCalls++
	return "", fmt.Errorf("unexpected Polar call during isolated parity")
}
func (provider *q23FakeProvider) Cancel(context.Context, string) error {
	provider.cancelCalls++
	return fmt.Errorf("unexpected Polar call during isolated parity")
}

type q23Queue struct {
	messages []subscriptions.ReminderMessage
}

func (queue *q23Queue) Send(_ context.Context, message subscriptions.ReminderMessage) error {
	queue.messages = append(queue.messages, message)
	return nil
}

type q23Mailer struct {
	calls int
	last  effects.RenewalReminderEmail
}

func (mailer *q23Mailer) SendRenewalReminder(_ context.Context, message effects.RenewalReminderEmail) error {
	mailer.calls++
	mailer.last = message
	return nil
}

type q23Notifier struct{}

func (q23Notifier) Dispatch(context.Context, effects.Notification) error { return nil }

func seedQ23SubscriptionData(t *testing.T, ctx context.Context, database *pgxpool.Pool, now time.Time, runID string) {
	t.Helper()
	users := []struct{ id, email, subject string }{
		{q23UserID, "q23-monthly@example.test", "parity-q23-subscriptions-" + runID},
		{q23OverdueUserID, "q23-overdue@example.test", "parity-q23-overdue-" + runID},
		{q23PendingUserID, "q23-pending@example.test", "parity-q23-pending-" + runID},
		{q23WebhookUserID, "q23-webhook@example.test", "parity-q23-webhook-" + runID},
	}
	for _, user := range users {
		_, err := database.Exec(ctx, `INSERT INTO users(id,email,name,name_source,picture_source,language,email_verified,cognito_sub,status,is_system_account,created_at,updated_at) VALUES($1::uuid,$2,'Parity Q23','USER','NONE','ES',true,$3,'ACTIVE',false,$4,$4) ON CONFLICT(id) DO UPDATE SET email=EXCLUDED.email,name=EXCLUDED.name,language=EXCLUDED.language,cognito_sub=EXCLUDED.cognito_sub,status='ACTIVE',updated_at=EXCLUDED.updated_at`, user.id, user.email, user.subject, now)
		if err != nil {
			t.Fatalf("insert Q23 user: %v", err)
		}
	}
	_, err := database.Exec(ctx, `INSERT INTO plans(id,code,name,price,billing_period,max_wallets,max_budgets,max_recurring_transactions,max_shared_wallets,max_wallet_members,dashboard_customization,can_create_shared_wallets,export_enabled,active,created_at,updated_at) VALUES($1::uuid,'PARITY_Q23_MONTHLY','Parity Q23 Monthly',12.50,'MONTHLY',3,8,4,2,5,false,true,false,true,$2,$2) ON CONFLICT(id) DO UPDATE SET active=true,price=EXCLUDED.price,billing_period=EXCLUDED.billing_period,updated_at=EXCLUDED.updated_at`, q23PlanID, now)
	if err != nil {
		t.Fatalf("insert Q23 plan: %v", err)
	}
	_, err = database.Exec(ctx, `DELETE FROM subscription_reminder_jobs WHERE subscription_id IN ($1::uuid,$2::uuid,$3::uuid)`, q23ActiveSubscriptionID, q23OverdueSubscriptionID, q23StalePendingID)
	if err != nil {
		t.Fatalf("clear Q23 reminder jobs: %v", err)
	}
	_, err = database.Exec(ctx, `DELETE FROM notifications WHERE user_id=$1::uuid AND type='SUBSCRIPTION_RENEWAL'`, q23UserID)
	if err != nil {
		t.Fatalf("clear Q23 notifications: %v", err)
	}
	_, err = database.Exec(ctx, `DELETE FROM subscriptions WHERE id IN ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid)`, q23ActiveSubscriptionID, q23DuplicatePendingID, q23OverdueSubscriptionID, q23StalePendingID, q23WebhookSubscriptionID)
	if err != nil {
		t.Fatalf("clear Q23 subscriptions: %v", err)
	}
	statements := []struct {
		id, user, status                   string
		created, next                      time.Time
		provider, checkoutRef, checkoutURL string
	}{
		{q23ActiveSubscriptionID, q23UserID, "ACTIVE", now, now.Add(48 * time.Hour), "polar", "", "https://checkout.example.test/monthly"},
		{q23DuplicatePendingID, q23UserID, "PENDING_ACTIVATION", now.Add(-time.Hour), time.Time{}, "polar", "q23-pending-checkout", "https://checkout.example.test/pending"},
		{q23OverdueSubscriptionID, q23OverdueUserID, "ACTIVE", now, now.Add(-96 * time.Hour), "polar", "", ""},
		{q23StalePendingID, q23PendingUserID, "PENDING_ACTIVATION", now.Add(-72 * time.Hour), time.Time{}, "polar", "", ""},
		{q23WebhookSubscriptionID, q23WebhookUserID, "PENDING_ACTIVATION", now, time.Time{}, "polar", "", ""},
	}
	for _, sub := range statements {
		var next any
		if !sub.next.IsZero() {
			next = sub.next
		}
		_, err := database.Exec(ctx, `INSERT INTO subscriptions(id,user_id,plan_id,status,billing_amount,starts_at,ends_at,next_billing_at,auto_renew,created_at,updated_at,provider,provider_customer_id,provider_subscription_id,provider_product_id,trial_ends_at,current_period_end,cancel_at_period_end,provider_event_at,checkout_reference,checkout_url,reminder_sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,12.50,$5,NULL,$6,true,$7,$7,$8,NULL,$9,NULL,NULL,NULL,false,NULL,NULLIF($10,''),NULLIF($11,''),NULL)`, sub.id, sub.user, q23PlanID, sub.status, now, next, sub.created, sub.provider, func() any {
			if sub.id == q23ActiveSubscriptionID {
				return "polar-q23-active"
			}
			return nil
		}(), sub.checkoutRef, sub.checkoutURL)
		if err != nil {
			t.Fatalf("insert Q23 subscription %s: %v", sub.id, err)
		}
	}
}

type q23Invocation struct {
	monolithStatus int
	monolithBody   string
	goResponse     events.APIGatewayV2HTTPResponse
}

func invokeSubscriptionBoth(t *testing.T, ctx context.Context, client *http.Client, base string, handler *subscriptions.Handler, privateKey []byte, issuer, clientID, method, path, body, subject string) q23Invocation {
	t.Helper()
	token, err := SignAccessToken(privateKey, issuer, subject, clientID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "en")
	request.Header.Set("X-Forwarded-For", parityTestSourceIP(method, path, subject))
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("invoke monolith subscription route %s: %v", path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	goPath := strings.Replace(path, "/api/v1/", "/api/v2/", 1)
	routeKey, params := subscriptionRoute(method, goPath)
	goResponse, err := handler.Handle(ctx, events.APIGatewayV2HTTPRequest{RawPath: goPath, Body: body, Headers: map[string]string{"accept-language": "en"}, PathParameters: params, RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: routeKey, HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: goPath}, Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": subject, "token_use": "access", "client_id": clientID}}}}})
	if err != nil {
		t.Fatalf("invoke Go subscription route %s: %v", goPath, err)
	}
	return q23Invocation{monolithStatus: response.StatusCode, monolithBody: string(raw), goResponse: goResponse}
}

func subscriptionRoute(method, path string) (string, map[string]string) {
	base := "/api/v2/subscriptions"
	switch path {
	case base, base + "/current", base + "/checkout", base + "/portal":
		return method + " " + path, nil
	}
	if strings.HasPrefix(path, base+"/") && strings.HasSuffix(path, "/cancel") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, base+"/"), "/cancel")
		return method + " " + base + "/{id}/cancel", map[string]string{"id": id}
	}
	return method + " " + path, nil
}

func assertSubscriptionHTTPParity(t *testing.T, result q23Invocation) {
	t.Helper()
	if result.monolithStatus != result.goResponse.StatusCode {
		t.Fatalf("subscription HTTP status differs: monolith=%d Go=%d body=%s Go body=%s", result.monolithStatus, result.goResponse.StatusCode, result.monolithBody, result.goResponse.Body)
	}
	var monolithValue, goValue any
	if err := json.Unmarshal([]byte(result.monolithBody), &monolithValue); err != nil {
		t.Fatalf("decode monolith subscription response: %v body=%s", err, result.monolithBody)
	}
	if err := json.Unmarshal([]byte(result.goResponse.Body), &goValue); err != nil {
		t.Fatalf("decode Go subscription response: %v body=%s", err, result.goResponse.Body)
	}
	monolithValue = normalizeSubscriptionResponse(monolithValue)
	goValue = normalizeSubscriptionResponse(goValue)
	if !reflect.DeepEqual(monolithValue, goValue) {
		monolithJSON, _ := json.Marshal(monolithValue)
		goJSON, _ := json.Marshal(goValue)
		t.Fatalf("subscription HTTP JSON differs: monolith=%s Go=%s", monolithJSON, goJSON)
	}
}

func assertPolarWebhookParity(t *testing.T, ctx context.Context, client *http.Client, monolithURL string, monolithDB, goDB *pgxpool.Pool, secret string, now time.Time) {
	t.Helper()
	eventAt := now.UTC().Format(time.RFC3339Nano)
	body, err := json.Marshal(map[string]any{"type": "subscription.active", "timestamp": eventAt, "data": map[string]any{"id": "polar-q23-webhook", "customer_id": "polar-customer-q23", "product_id": "polar-product-q23", "status": "active", "current_period_end": now.Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339Nano), "cancel_at_period_end": false, "modified_at": eventAt, "metadata": map[string]string{"userId": q23WebhookUserID}}})
	if err != nil {
		t.Fatal(err)
	}
	eventID, timestamp := "evt_q23_subscription_active", strconv.FormatInt(now.Unix(), 10)
	signature := polarWebhookSignature(secret, string(body), eventID, timestamp)
	goHandler := polar.NewHandler(polar.NewService(polar.NewRepository(goDB), nil), secret, nil)
	for attempt := 0; attempt < 2; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, monolithURL+"/api/v1/webhooks/polar", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("webhook-id", eventID)
		request.Header.Set("webhook-timestamp", timestamp)
		request.Header.Set("webhook-signature", signature)
		monolithResponse, err := client.Do(request)
		if err != nil {
			t.Fatalf("invoke monolith Polar webhook: %v", err)
		}
		monolithResponse.Body.Close()
		goResponse, err := goHandler.Handle(ctx, events.LambdaFunctionURLRequest{RawPath: "/api/v2/webhooks/polar", Body: string(body), Headers: map[string]string{"webhook-id": eventID, "webhook-timestamp": timestamp, "webhook-signature": signature}, RequestContext: events.LambdaFunctionURLRequestContext{HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: http.MethodPost, Path: "/api/v2/webhooks/polar"}}})
		if err != nil {
			t.Fatalf("invoke Go Polar webhook: %v", err)
		}
		if monolithResponse.StatusCode != goResponse.StatusCode || goResponse.Body != "" {
			t.Fatalf("Polar webhook response differs on delivery %d: monolith=%d Go=%d body=%q", attempt+1, monolithResponse.StatusCode, goResponse.StatusCode, goResponse.Body)
		}
	}
	assertPolarWebhookStateEqual(t, ctx, monolithDB, goDB)
}

func polarWebhookSignature(secret, body, eventID, timestamp string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(eventID + "." + timestamp + "." + body))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func assertPolarWebhookStateEqual(t *testing.T, ctx context.Context, monolithDB, goDB *pgxpool.Pool) {
	t.Helper()
	for label, database := range map[string]*pgxpool.Pool{"monolith": monolithDB, "Go": goDB} {
		var eventRows int
		if err := database.QueryRow(ctx, `SELECT count(*) FROM processed_payment_events WHERE event_id='evt_q23_subscription_active'`).Scan(&eventRows); err != nil || eventRows != 1 {
			t.Fatalf("%s processed Polar event rows=%d err=%v, want one", label, eventRows, err)
		}
	}
	var monolithState, goState string
	query := `SELECT jsonb_build_object('status',status,'provider',provider,'provider_subscription_id',provider_subscription_id,'provider_customer_id',provider_customer_id,'provider_product_id',provider_product_id,'next_billing_at',next_billing_at,'provider_event_at',provider_event_at,'auto_renew',auto_renew,'cancel_at_period_end',cancel_at_period_end)::text FROM subscriptions WHERE id=$1::uuid`
	if err := goDB.QueryRow(ctx, query, q23WebhookSubscriptionID).Scan(&goState); err != nil {
		t.Fatalf("read Go Polar webhook state: %v", err)
	}
	if err := monolithDB.QueryRow(ctx, query, q23WebhookSubscriptionID).Scan(&monolithState); err != nil {
		t.Fatalf("read monolith Polar webhook state: %v", err)
	}
	var monolithValue, goValue any
	if err := json.Unmarshal([]byte(monolithState), &monolithValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(goState), &goValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(monolithValue, goValue) {
		t.Fatalf("Polar webhook subscription differs: monolith=%s Go=%s", monolithState, goState)
	}
}

func normalizeSubscriptionResponse(value any) any {
	response, ok := value.(map[string]any)
	if !ok {
		return value
	}
	delete(response, "timestamp")
	if path, ok := response["path"].(string); ok {
		response["path"] = strings.Replace(path, "/api/v1/", "/api/v2/", 1)
	}
	return response
}

func runSubscriptionJob(t *testing.T, ctx context.Context, handler *subscriptions.JobHandler, job string) {
	t.Helper()
	detail, _ := json.Marshal(map[string]string{"job": job})
	if err := handler.Handle(ctx, events.CloudWatchEvent{Detail: detail}); err != nil {
		t.Fatalf("run Go subscription job %s: %v", job, err)
	}
}
func probe(t *testing.T, client *http.Client, url string) {
	t.Helper()
	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("trigger monolith subscription job %s: %v", url, err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("monolith subscription probe status=%d body=%s", response.StatusCode, raw)
	}
}
func assertSubscriptionStatusEqual(t *testing.T, ctx context.Context, monolith, goDB *pgxpool.Pool, id, want string) {
	t.Helper()
	for label, database := range map[string]*pgxpool.Pool{"monolith": monolith, "Go": goDB} {
		var got string
		if err := database.QueryRow(ctx, `SELECT status FROM subscriptions WHERE id=$1::uuid`, id).Scan(&got); err != nil {
			t.Fatalf("read %s Q23 subscription state: %v", label, err)
		}
		if got != want {
			t.Fatalf("%s subscription status=%s, want %s", label, got, want)
		}
	}
}
func sesSent(t *testing.T, client *http.Client, base string) int {
	t.Helper()
	response, err := client.Get(strings.TrimRight(base, "/") + "/stats")
	if err != nil {
		t.Fatalf("read SES stub stats: %v", err)
	}
	defer response.Body.Close()
	var stats struct {
		Sent int `json:"sent"`
	}
	if err := json.NewDecoder(response.Body).Decode(&stats); err != nil {
		t.Fatal(err)
	}
	return stats.Sent
}
func assertReminderRowsEqual(t *testing.T, ctx context.Context, monolith, goDB *pgxpool.Pool) {
	t.Helper()
	type reminderSnapshot struct {
		sent    bool
		title   string
		message string
		read    bool
		ref     *string
	}
	snapshots := make(map[string]reminderSnapshot, 2)
	for label, database := range map[string]*pgxpool.Pool{"monolith": monolith, "Go": goDB} {
		var snapshot reminderSnapshot
		if err := database.QueryRow(ctx, `SELECT s.reminder_sent_at IS NOT NULL,n.title,n.message,n."read",n.reference_id::text FROM subscriptions s JOIN notifications n ON n.user_id=s.user_id AND n.type='SUBSCRIPTION_RENEWAL' WHERE s.id=$1::uuid`, q23ActiveSubscriptionID).Scan(&snapshot.sent, &snapshot.title, &snapshot.message, &snapshot.read, &snapshot.ref); err != nil {
			t.Fatalf("read %s renewal reminder state: %v", label, err)
		}
		if !snapshot.sent || snapshot.read || snapshot.ref != nil {
			t.Fatalf("%s renewal reminder state=%+v", label, snapshot)
		}
		snapshots[label] = snapshot
	}
	if !reflect.DeepEqual(snapshots["monolith"], snapshots["Go"]) {
		t.Fatalf("renewal reminder state differs: monolith=%+v Go=%+v", snapshots["monolith"], snapshots["Go"])
	}
	if snapshots["monolith"].title != "Próximo cobro de tu suscripción" || !strings.Contains(snapshots["monolith"].message, "Parity Q23 Monthly") {
		t.Fatalf("renewal reminder localization differs from seeded ES user: %+v", snapshots["monolith"])
	}
}
