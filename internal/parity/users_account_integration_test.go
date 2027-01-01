//go:build integration

package parity

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/users"
	"github.com/jackc/pgx/v5/pgxpool"
)

const qDAccountOwnerID = "00000000-0000-4000-8000-000000000101"
const (
	qDUserExportRoute         = "GET /api/v1/users/me/export"
	qDUserDeleteRoute         = "DELETE /api/v1/users/me"
	qDUserDeletionCancelRoute = "POST /api/v1/users/me/deletion/cancel"
)

func TestUserExportAndDeletionLifecycleMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDSN, goDSN, goAdminDSN := os.Getenv("PARITY_DATABASE_URL"), os.Getenv("PARITY_WRITE_DATABASE_URL"), os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	sesStubURL := os.Getenv("PARITY_SES_STUB_URL")
	if monolithURL == "" || monolithDSN == "" || goDSN == "" || goAdminDSN == "" || sesStubURL == "" {
		t.Fatal("isolated monolith, parity databases, and SES stub are required")
	}
	monolithDB := qDOpenPool(t, ctx, monolithDSN)
	goDB := qDOpenPool(t, ctx, goDSN)
	goAdmin := qDOpenPool(t, ctx, goAdminDSN)
	beforeMonolith := readQDEndpointDeletionState(t, ctx, monolithDB)
	beforeGo := readQDEndpointDeletionState(t, ctx, goAdmin)
	t.Cleanup(func() {
		writeQDEndpointDeletionState(t, ctx, monolithDB, beforeMonolith)
		writeQDEndpointDeletionState(t, ctx, goAdmin, beforeGo)
	})
	writeQDEndpointDeletionState(t, ctx, monolithDB, qDDeletionState{status: "ACTIVE"})
	writeQDEndpointDeletionState(t, ctx, goAdmin, qDDeletionState{status: "ACTIVE"})

	mailer := &qDDeletionMailer{}
	handler := users.NewHandler(users.NewService(users.NewPostgresRepository(goDB), nil, users.Dependencies{DeletionMailer: mailer}), nil)

	// The export is a raw JSON download. Only generated timestamps may differ
	// between independently seeded databases; all user data must match.
	monolithHeaders, goResponse := assertQDEndpointParity(t, handler, "GET", "/api/v1/users/me/export", qDUserExportRoute, "", "", "parity-owner", nil, nil, normalizeQDEExportTimestamps)
	if !strings.Contains(strings.ToLower(monolithHeaders.Get("Cache-Control")), "no-store") || !strings.Contains(strings.ToLower(qDHeader(goResponse.Headers, "cache-control")), "no-store") {
		t.Fatalf("export must be non-cacheable: monolith=%q Go=%q", monolithHeaders.Get("Cache-Control"), qDHeader(goResponse.Headers, "cache-control"))
	}
	const downloadDisposition = `attachment; filename="bflow-data-export.json"`
	if got := monolithHeaders.Get("Content-Disposition"); got != downloadDisposition {
		t.Fatalf("monolith export disposition=%q want=%q", got, downloadDisposition)
	}
	if got := qDHeader(goResponse.Headers, "content-disposition"); got != downloadDisposition {
		t.Fatalf("Go export disposition=%q want=%q", got, downloadDisposition)
	}
	assertQDEndpointExportScope(t, goResponse.Body)

	client := &http.Client{Timeout: 10 * time.Second}
	requestedSESBefore := sesSent(t, client, sesStubURL)
	assertQDEndpointParity(t, handler, "DELETE", "/api/v1/users/me", qDUserDeleteRoute, "", "", "parity-owner", nil, nil)
	if got := sesSent(t, client, sesStubURL); got != requestedSESBefore+1 {
		t.Fatalf("monolith deletion request SES sends=%d want=%d", got-requestedSESBefore, 1)
	}
	if len(mailer.requested) != 1 || mailer.requested[0].to != "parity-owner@example.test" || mailer.requested[0].language != "ES" {
		t.Fatalf("Go deletion request email calls=%+v", mailer.requested)
	}
	if remaining := time.Until(mailer.requested[0].deadline); remaining < 29*24*time.Hour || remaining > 31*24*time.Hour {
		t.Fatalf("Go deletion grace period=%s want approximately 30 days", remaining)
	}
	monolithPending := readQDEndpointDeletionState(t, ctx, monolithDB)
	goPending := readQDEndpointDeletionState(t, ctx, goAdmin)
	if monolithPending.status != "PENDING_DELETION" || monolithPending.requestedAt == nil || goPending.status != monolithPending.status || goPending.requestedAt == nil {
		t.Fatalf("deletion request state differs: monolith=%+v Go=%+v", monolithPending, goPending)
	}
	if delta := monolithPending.requestedAt.Sub(*goPending.requestedAt); delta < -time.Minute || delta > time.Minute {
		t.Fatalf("deletion request times diverge: monolith=%s Go=%s", monolithPending.requestedAt, goPending.requestedAt)
	}
	duplicateRequestSESBefore := sesSent(t, client, sesStubURL)
	assertQDEndpointParity(t, handler, "DELETE", "/api/v1/users/me", qDUserDeleteRoute, "", "", "parity-owner", nil, nil)
	if got := sesSent(t, client, sesStubURL); got != duplicateRequestSESBefore || len(mailer.requested) != 1 {
		t.Fatalf("duplicate deletion request sent another notice: SES before=%d after=%d Go calls=%d", duplicateRequestSESBefore, got, len(mailer.requested))
	}

	cancelledSESBefore := sesSent(t, client, sesStubURL)
	assertQDEndpointParity(t, handler, "POST", "/api/v1/users/me/deletion/cancel", qDUserDeletionCancelRoute, "", "", "parity-owner", nil, nil)
	if got := sesSent(t, client, sesStubURL); got != cancelledSESBefore+1 {
		t.Fatalf("monolith deletion cancellation SES sends=%d want=%d", got-cancelledSESBefore, 1)
	}
	if len(mailer.cancelled) != 1 || mailer.cancelled[0].to != "parity-owner@example.test" || mailer.cancelled[0].language != "ES" {
		t.Fatalf("Go deletion cancellation email calls=%+v", mailer.cancelled)
	}
	monolithRestored := readQDEndpointDeletionState(t, ctx, monolithDB)
	goRestored := readQDEndpointDeletionState(t, ctx, goAdmin)
	if monolithRestored.status != "ACTIVE" || monolithRestored.requestedAt != nil || goRestored.status != monolithRestored.status || goRestored.requestedAt != nil {
		t.Fatalf("deletion cancellation state differs: monolith=%+v Go=%+v", monolithRestored, goRestored)
	}
	duplicateCancelSESBefore := sesSent(t, client, sesStubURL)
	assertQDEndpointParity(t, handler, "POST", "/api/v1/users/me/deletion/cancel", qDUserDeletionCancelRoute, "", "", "parity-owner", nil, nil)
	if got := sesSent(t, client, sesStubURL); got != duplicateCancelSESBefore || len(mailer.cancelled) != 1 {
		t.Fatalf("duplicate deletion cancellation sent another notice: SES before=%d after=%d Go calls=%d", duplicateCancelSESBefore, got, len(mailer.cancelled))
	}
}

type qDDeletionEmailCall struct {
	to, name, language string
	deadline           time.Time
}

type qDDeletionMailer struct {
	requested []qDDeletionEmailCall
	cancelled []qDDeletionEmailCall
}

func (mailer *qDDeletionMailer) SendRequested(_ context.Context, to, name, language string, deadline time.Time) error {
	mailer.requested = append(mailer.requested, qDDeletionEmailCall{to: to, name: name, language: language, deadline: deadline})
	return nil
}

func (mailer *qDDeletionMailer) SendCancelled(_ context.Context, to, name, language string) error {
	mailer.cancelled = append(mailer.cancelled, qDDeletionEmailCall{to: to, name: name, language: language})
	return nil
}

type qDDeletionState struct {
	status      string
	requestedAt *time.Time
}

func readQDEndpointDeletionState(t *testing.T, ctx context.Context, database *pgxpool.Pool) qDDeletionState {
	t.Helper()
	var state qDDeletionState
	var requestedAt sql.NullTime
	if err := database.QueryRow(ctx, `SELECT status::text,deletion_requested_at FROM users WHERE id=$1::uuid`, qDAccountOwnerID).Scan(&state.status, &requestedAt); err != nil {
		t.Fatalf("read account lifecycle state: %v", err)
	}
	if requestedAt.Valid {
		value := requestedAt.Time
		state.requestedAt = &value
	}
	return state
}

func writeQDEndpointDeletionState(t *testing.T, ctx context.Context, database *pgxpool.Pool, state qDDeletionState) {
	t.Helper()
	if _, err := database.Exec(ctx, `UPDATE users SET status=$2,deletion_requested_at=$3 WHERE id=$1::uuid`, qDAccountOwnerID, state.status, state.requestedAt); err != nil {
		t.Errorf("restore account lifecycle state: %v", err)
	}
}

func normalizeQDEExportTimestamps(response map[string]any) {
	delete(response, "exportedAt")
	if profile, ok := response["profile"].(map[string]any); ok {
		delete(profile, "createdAt")
	}
	for _, key := range []string{"wallets", "expenses", "incomes"} {
		if rows, ok := response[key].([]any); ok {
			for _, value := range rows {
				if row, ok := value.(map[string]any); ok {
					delete(row, "joinedAt")
					delete(row, "createdAt")
				}
			}
		}
	}
}

func assertQDEndpointExportScope(t *testing.T, body string) {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("decode Go user export: %v", err)
	}
	profile, ok := result["profile"].(map[string]any)
	if !ok || profile["id"] != qDAccountOwnerID {
		t.Fatalf("export profile is not scoped to the requester: %+v", result["profile"])
	}
	if !qDExportHasID(result["wallets"], "walletId", "00000000-0000-4000-8000-000000000201") || qDExportHasID(result["wallets"], "walletId", "00000000-0000-4000-8000-000000000202") {
		t.Fatalf("export wallet memberships are missing or include another user's wallet: %+v", result["wallets"])
	}
	if !qDExportHasID(result["expenses"], "id", "00000000-0000-4000-8000-000000000401") || qDExportHasID(result["incomes"], "id", "00000000-0000-4000-8000-000000000501") {
		t.Fatalf("export transactions are missing or include another user's contribution: expenses=%+v incomes=%+v", result["expenses"], result["incomes"])
	}
}

func qDExportHasID(value any, field, id string) bool {
	rows, ok := value.([]any)
	if !ok {
		return false
	}
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if ok && row[field] == id {
			return true
		}
	}
	return false
}

func qDHeader(headers map[string]string, name string) string {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}
