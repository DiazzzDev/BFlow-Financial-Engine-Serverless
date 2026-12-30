//go:build integration

package parity

import (
	"context"
	"os"
	"sort"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/wallets"
)

const qDParityWalletID = "00000000-0000-4000-8000-000000000201"

func TestWalletInvitationReadOperationsMatchMonolith(t *testing.T) {
	ctx := context.Background()
	_ = qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_DATABASE_URL"))
	goPool := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_DATABASE_URL"))
	handler := wallets.NewWriteHandler(wallets.NewWriteService(wallets.NewWriteRepository(goPool, goPool)), nil)
	cases := []struct {
		name, path, routeKey, query string
		pathParameters              map[string]string
	}{
		{name: "sent invitations", path: "/api/v1/wallets/" + qDParityWalletID + "/invitations/sent", routeKey: "GET /api/v1/wallets/{walletId}/invitations/sent", pathParameters: map[string]string{"walletId": qDParityWalletID}},
		{name: "pending invitations", path: "/api/v1/wallets/invitations", routeKey: "GET /api/v1/wallets/invitations"},
		{name: "collaborator search", path: "/api/v1/wallets/" + qDParityWalletID + "/collaborators/search", routeKey: "GET /api/v1/wallets/{walletId}/collaborators/search", query: "query=Parity", pathParameters: map[string]string{"walletId": qDParityWalletID}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var normalize []func(map[string]any)
			if test.name == "collaborator search" {
				normalize = append(normalize, normalizeQDDataByID)
			}
			assertQDEndpointParity(t, handler, "GET", test.path, test.routeKey, test.query, "", "parity-owner", test.pathParameters, nil, normalize...)
		})
	}
}

func normalizeQDDataByID(response map[string]any) {
	items, ok := response["data"].([]any)
	if !ok {
		return
	}
	sort.Slice(items, func(i, j int) bool {
		left, leftOK := items[i].(map[string]any)
		right, rightOK := items[j].(map[string]any)
		if !leftOK || !rightOK {
			return false
		}
		leftID, _ := left["id"].(string)
		rightID, _ := right["id"].(string)
		return leftID < rightID
	})
}

func requiredQDErrorEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is required for isolated parity", name)
	}
	return value
}
