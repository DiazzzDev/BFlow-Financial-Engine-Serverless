//go:build integration

package maintenance

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/joblock"
	"github.com/jackc/pgx/v5/pgxpool"
)

const parityOwnerID = "00000000-0000-4000-8000-000000000101"

type cleanupFixture struct {
	expiredInvitation  string
	validInvitation    string
	expense            string
	upload             string
	pendingOrphan      string
	uploadedOrphan     string
	pendingReferenced  string
	uploadedReferenced string
	keys               map[string]string
}

func TestCleanupJobsMatchMonolithInIsolatedDocker(t *testing.T) {
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_MAINTENANCE_PROBE_URL"), "/")
	stubURL := strings.TrimRight(os.Getenv("PARITY_S3_STUB_CONTROL_URL"), "/")
	monolithDBURL := os.Getenv("PARITY_DATABASE_URL")
	appDBURL := os.Getenv("PARITY_WRITE_DATABASE_URL")
	adminDBURL := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if monolithURL == "" || stubURL == "" || monolithDBURL == "" || appDBURL == "" || adminDBURL == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("isolated monolith probe, S3 stub, and database URLs are required")
		}
		t.Skip("set isolated monolith probe, S3 stub, and database URLs")
	}
	ctx := context.Background()
	monolithDB := openPool(t, ctx, monolithDBURL)
	appDB := openPool(t, ctx, appDBURL)
	adminDB := openPool(t, ctx, adminDBURL)
	monolithFixture := seedCleanupFixture(t, ctx, monolithDB, "monolith")
	goFixture := seedCleanupFixture(t, ctx, adminDB, "go")

	client := &http.Client{Timeout: 45 * time.Second}
	resetS3Deletes(t, ctx, client, stubURL)
	postProbe(t, ctx, client, monolithURL+"/wallet-invitation-cleanup")
	postProbe(t, ctx, client, monolithURL+"/stored-file-cleanup")
	monolithDeletes := readS3Deletes(t, ctx, client, stubURL)
	assertInvitationState(t, ctx, monolithDB, monolithFixture)
	assertFileState(t, ctx, monolithDB, monolithFixture, true)

	resetS3Deletes(t, ctx, client, stubURL)
	endpoint := os.Getenv("PARITY_S3_ENDPOINT")
	storage := effects.NewS3ObjectStorage(s3.New(s3.Options{
		Region: "us-east-1", BaseEndpoint: &endpoint, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider("local-only", "local-only", ""),
	}), "bflow-parity-unused")
	service := NewService(NewRepository(appDB, appDB), storage)
	handler := NewHandler(service, nil, joblock.New(appDB))
	invokeMaintenanceJob(t, ctx, handler, "wallet-invitation-cleanup")
	invokeMaintenanceJob(t, ctx, handler, "stored-file-cleanup")
	goDeletes := readS3Deletes(t, ctx, client, stubURL)
	assertInvitationState(t, ctx, adminDB, goFixture)
	assertFileState(t, ctx, adminDB, goFixture, false)
	assertCleanupAudit(t, ctx, adminDB, goFixture)

	wantMonolithDeletes := sortedKeys(monolithFixture.keys["pending-orphan"], monolithFixture.keys["uploaded-orphan"], monolithFixture.keys["pending-referenced"])
	wantGoDeletes := sortedKeys(goFixture.keys["pending-orphan"], goFixture.keys["uploaded-orphan"])
	if fmt.Sprint(monolithDeletes) != fmt.Sprint(wantMonolithDeletes) {
		t.Fatalf("monolith S3 deletes=%v, want %v", monolithDeletes, wantMonolithDeletes)
	}
	if fmt.Sprint(goDeletes) != fmt.Sprint(wantGoDeletes) {
		t.Fatalf("Go S3 deletes=%v, want %v", goDeletes, wantGoDeletes)
	}
}

func seedCleanupFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool, label string) cleanupFixture {
	t.Helper()
	fixture := cleanupFixture{keys: make(map[string]string)}
	fixture.expiredInvitation, fixture.validInvitation = newTestUUID(t), newTestUUID(t)
	fixture.expense, fixture.upload = newTestUUID(t), newTestUUID(t)
	fixture.pendingOrphan, fixture.uploadedOrphan = newTestUUID(t), newTestUUID(t)
	fixture.pendingReferenced, fixture.uploadedReferenced = newTestUUID(t), newTestUUID(t)
	t.Cleanup(func() { cleanupFixtureRows(t, ctx, pool, fixture) })
	for _, name := range []string{"pending-orphan", "uploaded-orphan", "pending-referenced", "uploaded-referenced"} {
		fixture.keys[name] = "users/" + parityOwnerID + "/cleanup-" + label + "/" + newTestUUID(t) + ".pdf"
	}
	_, err := pool.Exec(ctx, `INSERT INTO wallet_invitations
		(id,wallet_id,invited_by_user_id,invited_email,status,token,expires_at,created_at)
		VALUES ($1,'00000000-0000-4000-8000-000000000201',$3,$4,'PENDING',$5,now()-interval '1 hour',now()),
		       ($2,'00000000-0000-4000-8000-000000000201',$3,$6,'PENDING',$7,now()+interval '1 day',now())`,
		fixture.expiredInvitation, fixture.validInvitation, parityOwnerID,
		"cleanup-expired-"+fixture.expiredInvitation+"@example.test", "cleanup-token-expired-"+fixture.expiredInvitation,
		"cleanup-valid-"+fixture.validInvitation+"@example.test", "cleanup-token-valid-"+fixture.validInvitation)
	if err != nil {
		t.Fatalf("seed cleanup invitations: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO stored_files
		(id,user_id,object_key,original_filename,content_type,size_bytes,status,created_at,updated_at)
		VALUES ($1,$5,$6,'old.pdf','application/pdf',1,'PENDING',now()-interval '48 hours',now()),
		       ($2,$5,$7,'old.pdf','application/pdf',1,'UPLOADED',now()-interval '8 days',now()),
		       ($3,$5,$8,'old.pdf','application/pdf',1,'PENDING',now()-interval '48 hours',now()),
		       ($4,$5,$9,'old.pdf','application/pdf',1,'UPLOADED',now()-interval '8 days',now())`,
		fixture.pendingOrphan, fixture.uploadedOrphan, fixture.pendingReferenced, fixture.uploadedReferenced,
		parityOwnerID, fixture.keys["pending-orphan"], fixture.keys["uploaded-orphan"],
		fixture.keys["pending-referenced"], fixture.keys["uploaded-referenced"])
	if err != nil {
		t.Fatalf("seed cleanup stored files: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO expenses
		(id,title,amount,date,wallet_id,category_id,user_id,source,created_at,edit_count,
		 categorization_changes,auto_generated,recurring,is_default,receipt_file_id)
		VALUES ($1,'cleanup parity',1,current_date,'00000000-0000-4000-8000-000000000201',
		 '00000000-0000-4000-8000-000000000301',$2,'manual',now(),0,0,false,false,false,$3)`,
		fixture.expense, parityOwnerID, fixture.pendingReferenced)
	if err != nil {
		t.Fatalf("seed referenced pending file: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO receipt_uploads (id,user_id,stored_file_id,wallet_id,status)
		VALUES ($1,$2,$3,'00000000-0000-4000-8000-000000000201','RECEIVED')`,
		fixture.upload, parityOwnerID, fixture.uploadedReferenced)
	if err != nil {
		t.Fatalf("seed referenced uploaded file: %v", err)
	}
	return fixture
}

func invokeMaintenanceJob(t *testing.T, ctx context.Context, handler *Handler, job string) {
	t.Helper()
	detail, err := json.Marshal(map[string]string{"job": job})
	if err != nil {
		t.Fatal(err)
	}
	if err := handler.Handle(ctx, events.CloudWatchEvent{Detail: detail}); err != nil {
		t.Fatalf("Go maintenance job %q: %v", job, err)
	}
}

func assertInvitationState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fixture cleanupFixture) {
	t.Helper()
	var status string
	var respondedAt *time.Time
	if err := pool.QueryRow(ctx, "SELECT status,responded_at FROM wallet_invitations WHERE id=$1", fixture.expiredInvitation).Scan(&status, &respondedAt); err != nil {
		t.Fatal(err)
	}
	if status != "EXPIRED" || respondedAt == nil {
		t.Fatalf("expired invitation state=%s/%v, want EXPIRED/responded", status, respondedAt)
	}
	if err := pool.QueryRow(ctx, "SELECT status FROM wallet_invitations WHERE id=$1", fixture.validInvitation).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "PENDING" {
		t.Fatalf("valid invitation status=%s, want PENDING", status)
	}
}

func assertFileState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fixture cleanupFixture, monolith bool) {
	t.Helper()
	removed := map[string]bool{
		fixture.pendingOrphan: true, fixture.uploadedOrphan: true,
	}
	if monolith {
		removed[fixture.pendingReferenced] = true
	}
	for id, wantPresent := range map[string]bool{
		fixture.pendingOrphan: false, fixture.uploadedOrphan: false,
		fixture.pendingReferenced:  !removed[fixture.pendingReferenced],
		fixture.uploadedReferenced: true,
	} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM stored_files WHERE id=$1", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if (count == 1) != wantPresent {
			t.Fatalf("stored file %s present=%v, want %v", id, count == 1, wantPresent)
		}
	}
}

func assertCleanupAudit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fixture cleanupFixture) {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records
		WHERE correlation_id = ANY($1::text[]) AND actor_type='SYSTEM'
		AND source='INTERNAL' AND path='/jobs/storedFileCleanup'
		AND resource_type='STORED_FILES' AND result='SUCCESS'`,
		[]string{"storedFileCleanup:" + fixture.pendingOrphan, "storedFileCleanup:" + fixture.uploadedOrphan}).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("stored file cleanup audit rows=%d, want 2", count)
	}
}

func cleanupFixtureRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fixture cleanupFixture) {
	t.Helper()
	correlationIDs := []string{"storedFileCleanup:" + fixture.pendingOrphan, "storedFileCleanup:" + fixture.uploadedOrphan}
	if _, err := pool.Exec(ctx, "DELETE FROM audit_records WHERE correlation_id = ANY($1::text[])", correlationIDs); err != nil {
		t.Errorf("clean cleanup audit fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM expenses WHERE id=$1", fixture.expense); err != nil {
		t.Errorf("clean cleanup expense fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM receipt_uploads WHERE id=$1", fixture.upload); err != nil {
		t.Errorf("clean cleanup upload fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM wallet_invitations WHERE id = ANY($1::uuid[])", []string{fixture.expiredInvitation, fixture.validInvitation}); err != nil {
		t.Errorf("clean cleanup invitation fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM stored_files WHERE id = ANY($1::uuid[])`, []string{
		fixture.pendingOrphan, fixture.uploadedOrphan, fixture.pendingReferenced, fixture.uploadedReferenced,
	}); err != nil {
		t.Errorf("clean cleanup stored file fixture: %v", err)
	}
}

func postProbe(t *testing.T, ctx context.Context, client *http.Client, url string) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("invoke monolith maintenance probe: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("monolith maintenance probe status=%d, want 200", response.StatusCode)
	}
}

func resetS3Deletes(t *testing.T, ctx context.Context, client *http.Client, stubURL string) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, stubURL+"/__reset", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("reset isolated S3 deletes: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("reset isolated S3 status=%d, want 204", response.StatusCode)
	}
}

func readS3Deletes(t *testing.T, ctx context.Context, client *http.Client, stubURL string) []string {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, stubURL+"/__deleted", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("read isolated S3 deletes: %v", err)
	}
	defer response.Body.Close()
	var keys []string
	if err := json.NewDecoder(response.Body).Decode(&keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

func sortedKeys(keys ...string) []string {
	sort.Strings(keys)
	return keys
}

func newTestUUID(t *testing.T) string {
	t.Helper()
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		t.Fatal(err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", bytes[:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:])
}
