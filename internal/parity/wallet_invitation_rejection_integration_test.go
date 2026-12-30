//go:build integration

package parity

import (
	"context"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/wallets"
)

func TestWalletInvitationWriteRejectionsMatchMonolith(t *testing.T) {
	ctx := context.Background()
	goPool := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_DATABASE_URL"))
	handler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goPool, goPool)), nil)
	cases := []struct {
		name, method, path, routeKey, body, subject string
		pathParameters                              map[string]string
	}{
		{name: "create rejects empty email", method: "POST", path: "/api/v1/wallets/" + qDParityWalletID + "/invitations", routeKey: "POST /api/v1/wallets/{walletId}/invitations", body: `{"invitedEmail":""}`, subject: "parity-recurring", pathParameters: map[string]string{"walletId": qDParityWalletID}},
		{name: "accept by missing token", method: "POST", path: "/api/v1/wallets/invitations/q-d-missing-token/accept", routeKey: "POST /api/v1/wallets/invitations/{token}/accept", subject: "parity-outsider", pathParameters: map[string]string{"token": "q-d-missing-token"}},
		{name: "reject by missing token", method: "POST", path: "/api/v1/wallets/invitations/q-d-missing-token/reject", routeKey: "POST /api/v1/wallets/invitations/{token}/reject", subject: "parity-member", pathParameters: map[string]string{"token": "q-d-missing-token"}},
		{name: "accept by missing id", method: "POST", path: "/api/v1/wallets/invitations/id/00000000-0000-4000-8000-000000009499/accept", routeKey: "POST /api/v1/wallets/invitations/id/{invitationId}/accept", subject: "parity-csv-owner", pathParameters: map[string]string{"invitationId": "00000000-0000-4000-8000-000000009499"}},
		{name: "reject by missing id", method: "POST", path: "/api/v1/wallets/invitations/id/00000000-0000-4000-8000-000000009499/reject", routeKey: "POST /api/v1/wallets/invitations/id/{invitationId}/reject", subject: "parity-q23-overdue", pathParameters: map[string]string{"invitationId": "00000000-0000-4000-8000-000000009499"}},
		{name: "cancel missing id", method: "DELETE", path: "/api/v1/wallets/invitations/00000000-0000-4000-8000-000000009499", routeKey: "DELETE /api/v1/wallets/invitations/{invitationId}", subject: "parity-q23-pending", pathParameters: map[string]string{"invitationId": "00000000-0000-4000-8000-000000009499"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			assertQDEndpointParity(t, handler, test.method, test.path, test.routeKey, "", test.body, test.subject, test.pathParameters, nil)
		})
	}
}
