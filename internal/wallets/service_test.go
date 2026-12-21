package wallets

import (
	"context"
	"errors"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

func TestServiceDelegatesAuthorizationWithEndpointOperation(t *testing.T) {
	var operation authz.ReadOperation
	var memberUserID, memberWalletID string
	service := NewService(nil, nil, func(_ context.Context, subject string, current authz.ReadOperation) (string, error) {
		if subject != "cognito-subject" {
			t.Fatalf("subject = %q", subject)
		}
		operation = current
		return "user-id", nil
	}, func(_ context.Context, userID, walletID string) error {
		memberUserID, memberWalletID = userID, walletID
		return nil
	})

	userID, err := service.ResolveUser(context.Background(), "cognito-subject", authz.WalletExpenses)
	if err != nil {
		t.Fatalf("ResolveUser() error = %v", err)
	}
	if err := service.RequireWalletMember(context.Background(), userID, "wallet-id"); err != nil {
		t.Fatalf("RequireWalletMember() error = %v", err)
	}
	if operation != authz.WalletExpenses || memberUserID != "user-id" || memberWalletID != "wallet-id" {
		t.Fatalf("authorization state = operation %q, user %q, wallet %q", operation, memberUserID, memberWalletID)
	}
}

func TestServicePreservesAuthorizationErrors(t *testing.T) {
	authorizationError := errors.New("authorization failed")
	service := NewService(nil, nil, func(context.Context, string, authz.ReadOperation) (string, error) {
		return "", authorizationError
	}, func(context.Context, string, string) error { return nil })

	_, err := service.ResolveUser(context.Background(), "subject", authz.WalletList)
	if !errors.Is(err, authorizationError) {
		t.Fatalf("ResolveUser() error = %v, want wrapped authorization error", err)
	}
}
