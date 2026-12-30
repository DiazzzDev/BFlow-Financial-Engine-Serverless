//go:build integration

package parity

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
	"github.com/diazzzdev/bflow-serverless/internal/wallets"
	"github.com/jackc/pgx/v5/pgxpool"
)

const qDInvitationIDPrefix = "00000000-0000-4000-8000-0000000095"
const qDInvitationWalletID = "00000000-0000-4000-8000-000000000210"

type qDInvitationEmailSender struct{ sent []effects.Email }

func (sender *qDInvitationEmailSender) Send(_ context.Context, email effects.Email) error {
	sender.sent = append(sender.sent, email)
	return nil
}

func TestWalletInvitationSuccessfulWritesMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithDB := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_DATABASE_URL"))
	goAdmin := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_ADMIN_DATABASE_URL"))
	goPool := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_DATABASE_URL"))
	invitationIDs := []string{qDInvitationIDPrefix + "01"}
	seedQDSuccessfulInvitationRows(t, ctx, monolithDB, invitationIDs)
	seedQDSuccessfulInvitationRows(t, ctx, goAdmin, invitationIDs)
	t.Cleanup(func() {
		cleanupQDSuccessfulInvitationRows(t, ctx, monolithDB, invitationIDs)
		cleanupQDSuccessfulInvitationRows(t, ctx, goAdmin, invitationIDs)
	})

	sender := &qDInvitationEmailSender{}
	mailer := effects.NewWalletInvitationMailer(sender, "https://example.test/logo.png", "support@example.test", "https://example.test")
	handler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goPool, goPool), mailer), nil)

	createdEmail := "parity-q-d-" + strings.ReplaceAll(qDNewUUID(t), "-", "") + "@example.test"
	t.Cleanup(func() {
		cleanupQDInvitationByEmail(t, ctx, monolithDB, createdEmail)
		cleanupQDInvitationByEmail(t, ctx, goAdmin, createdEmail)
	})
	body := fmt.Sprintf(`{"invitedEmail":%q}`, createdEmail)
	sesSentBefore := qDSESMessagesSent(t)
	assertQDEndpointParity(t, handler, "POST", "/api/v1/wallets/"+qDInvitationWalletID+"/invitations", "POST /api/v1/wallets/{walletId}/invitations", "", body, "parity-recurring", map[string]string{"walletId": qDInvitationWalletID}, nil, normalizeQDInvitationResponse)
	if len(sender.sent) != 1 || sender.sent[0].To != createdEmail || sender.sent[0].Subject != "BFlow wallet invitation" || !strings.Contains(sender.sent[0].HTML, "Parity Recurring Wallet") || !strings.Contains(sender.sent[0].HTML, "Te han invitado a colaborar") {
		t.Fatalf("Go invitation email did not target the requested recipient with the wallet template: %+v", sender.sent)
	}
	if got := qDSESMessagesSent(t); got != sesSentBefore+1 {
		t.Fatalf("isolated monolith SES sends=%d, want %d after invitation", got, sesSentBefore+1)
	}

	cases := []struct {
		name, method, path, routeKey, subject, invitedEmail string
		pathParameters                                      map[string]string
	}{
		{name: "accept by token", method: "POST", path: "/api/v1/wallets/invitations/q-d-success-token/accept", routeKey: "POST /api/v1/wallets/invitations/{token}/accept", subject: "parity-outsider", invitedEmail: "parity-outsider@example.test", pathParameters: map[string]string{"token": "q-d-success-token"}},
		{name: "reject by token", method: "POST", path: "/api/v1/wallets/invitations/q-d-success-token/reject", routeKey: "POST /api/v1/wallets/invitations/{token}/reject", subject: "parity-member", invitedEmail: "parity-member@example.test", pathParameters: map[string]string{"token": "q-d-success-token"}},
		{name: "accept by id", method: "POST", path: "/api/v1/wallets/invitations/id/" + invitationIDs[0] + "/accept", routeKey: "POST /api/v1/wallets/invitations/id/{invitationId}/accept", subject: "parity-csv-owner", invitedEmail: "parity-csv-owner@example.test", pathParameters: map[string]string{"invitationId": invitationIDs[0]}},
		{name: "reject by id", method: "POST", path: "/api/v1/wallets/invitations/id/" + invitationIDs[0] + "/reject", routeKey: "POST /api/v1/wallets/invitations/id/{invitationId}/reject", subject: "parity-recurring", invitedEmail: "parity-recurring@example.test", pathParameters: map[string]string{"invitationId": invitationIDs[0]}},
		{name: "cancel by id", method: "DELETE", path: "/api/v1/wallets/invitations/" + invitationIDs[0], routeKey: "DELETE /api/v1/wallets/invitations/{invitationId}", subject: "parity-recurring", invitedEmail: "parity-q-d-cancel@example.test", pathParameters: map[string]string{"invitationId": invitationIDs[0]}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			resetQDSuccessfulInvitation(t, ctx, monolithDB, invitationIDs[0], test.invitedEmail)
			resetQDSuccessfulInvitation(t, ctx, goAdmin, invitationIDs[0], test.invitedEmail)
			assertQDEndpointParity(t, handler, test.method, test.path, test.routeKey, "", "", test.subject, test.pathParameters, nil, normalizeQDInvitationResponse)
			status := invitationStatusFor(test.method, test.path)
			assertQDInvitationStatus(t, ctx, monolithDB, invitationIDs, []string{status})
			assertQDInvitationStatus(t, ctx, goAdmin, invitationIDs, []string{status})
		})
	}
}

func seedQDSuccessfulInvitationRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, invitationIDs []string) {
	t.Helper()
	result, err := pool.Exec(ctx, `INSERT INTO wallet_invitations(id,wallet_id,invited_by_user_id,invited_user_id,invited_email,status,token,expires_at,created_at)
SELECT $1::uuid,$2::uuid,wu.user_id,u.id,$3::varchar,'PENDING',$4,now()+interval '7 days',now()
FROM wallet_users wu JOIN users u ON lower(u.email)=lower($3::text)
WHERE wu.wallet_id=$2::uuid AND wu.role='OWNER'`, invitationIDs[0], qDInvitationWalletID, "parity-outsider@example.test", "q-d-success-token")
	if err != nil {
		t.Fatalf("seed successful invitation parity fixture: %v", err)
	}
	if result.RowsAffected() != 1 {
		t.Fatalf("seed successful invitation parity fixture inserted %d rows, want 1", result.RowsAffected())
	}
}

func resetQDSuccessfulInvitation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, email string) {
	t.Helper()
	acceptedUsers := []string{"00000000-0000-4000-8000-000000000103", "00000000-0000-4000-8000-000000000106"}
	if _, err := pool.Exec(ctx, `DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=ANY($2::uuid[])`, qDInvitationWalletID, acceptedUsers); err != nil {
		t.Fatalf("reset accepted invitation members: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE wallet_invitations SET status='CANCELED',responded_at=now() WHERE wallet_id=$1::uuid AND id<>$2::uuid AND status='PENDING'`, qDInvitationWalletID, id); err != nil {
		t.Fatalf("clear other pending invitation fixtures: %v", err)
	}
	var userID string
	err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(email)=lower($1)`, email).Scan(&userID)
	if err != nil && email != "parity-q-d-cancel@example.test" {
		t.Fatalf("resolve invited user %s: %v", email, err)
	}
	result, err := pool.Exec(ctx, `UPDATE wallet_invitations SET invited_user_id=NULLIF($2,'')::uuid,invited_email=$3,status='PENDING',responded_at=NULL,expires_at=now()+interval '7 days' WHERE id=$1::uuid`, id, userID, email)
	if err != nil {
		t.Fatalf("reset invitation fixture: %v", err)
	}
	if result.RowsAffected() != 1 {
		t.Fatalf("reset invitation fixture updated %d rows, want 1", result.RowsAffected())
	}
}

func invitationStatusFor(method, path string) string {
	switch {
	case method == "DELETE":
		return "CANCELED"
	case strings.HasSuffix(path, "/accept"):
		return "ACCEPTED"
	default:
		return "REJECTED"
	}
}

func cleanupQDInvitationByEmail(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM notifications WHERE reference_id IN (SELECT id FROM wallet_invitations WHERE invited_email=$1)`, email); err != nil {
		t.Errorf("remove created invitation notifications: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM wallet_invitations WHERE invited_email=$1`, email); err != nil {
		t.Errorf("remove created invitation: %v", err)
	}
}

func cleanupQDSuccessfulInvitationRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ids []string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM wallet_invitations WHERE id=ANY($1::uuid[])`, ids); err != nil {
		t.Errorf("remove invitation parity fixtures: %v", err)
	}
	userIDs := []string{"00000000-0000-4000-8000-000000000103", "00000000-0000-4000-8000-000000000106"}
	if _, err := pool.Exec(ctx, `DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=ANY($2::uuid[])`, qDInvitationWalletID, userIDs); err != nil {
		t.Errorf("remove accepted invitation memberships: %v", err)
	}
}

func assertQDInvitationStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ids, statuses []string) {
	t.Helper()
	for index, id := range ids {
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM wallet_invitations WHERE id=$1::uuid`, id).Scan(&status); err != nil {
			t.Fatalf("read invitation status %s: %v", id, err)
		}
		if status != statuses[index] {
			t.Fatalf("invitation %s status=%s, want %s", id, status, statuses[index])
		}
	}
}

func normalizeQDInvitationResponse(response map[string]any) {
	data, ok := response["data"].(map[string]any)
	if !ok {
		return
	}
	for _, field := range []string{"token", "expiresAt", "createdAt", "updatedAt"} {
		delete(data, field)
	}
	if _, isInvitation := data["invitedEmail"]; isInvitation {
		delete(data, "id")
	}
}

func qDSESMessagesSent(t *testing.T) int {
	t.Helper()
	base := strings.TrimRight(requiredQDErrorEnv(t, "PARITY_SES_STUB_URL"), "/")
	response, err := http.Get(base + "/stats")
	if err != nil {
		t.Fatalf("read isolated SES stub stats: %v", err)
	}
	defer response.Body.Close()
	var stats struct {
		Sent int `json:"sent"`
	}
	if err := json.NewDecoder(response.Body).Decode(&stats); err != nil {
		t.Fatalf("decode isolated SES stub stats: %v", err)
	}
	return stats.Sent
}
