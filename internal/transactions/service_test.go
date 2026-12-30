package transactions

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type fakeRepository struct {
	request ListRequest
	result  Page
	called  bool
}

func (repository *fakeRepository) List(_ context.Context, request ListRequest) (Page, error) {
	repository.called = true
	repository.request = request
	return repository.result, nil
}

func TestServiceListDelegatesRequest(t *testing.T) {
	repository := &fakeRepository{result: Page{Total: 4}}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) { return "", nil },
		func(context.Context, string, string) error { return nil },
	)
	request := ListRequest{UserID: "user-id", WalletID: "wallet-id", Page: paging.Request{Number: 2, Size: 3}}
	got, err := service.List(context.Background(), request)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if !repository.called || repository.request.UserID != request.UserID ||
		repository.request.WalletID != request.WalletID || !reflect.DeepEqual(repository.request.Page, request.Page) || got.Total != 4 {
		t.Fatalf("List() delegation = request %+v result %+v called %t", repository.request, got, repository.called)
	}
}

//nolint:gocognit // Keep the authorization failure matrix and repository non-call assertion together.
func TestServiceAuthorizationStopsBeforeRepository(t *testing.T) {
	tests := []struct {
		name          string
		resolveErr    error
		membershipErr error
		wantErr       error
	}{
		{name: "not a member", membershipErr: authz.ErrWalletMembership, wantErr: authz.ErrWalletMembership},
		{name: "wallet does not exist", membershipErr: authz.ErrWalletMembership, wantErr: authz.ErrWalletMembership},
		{name: "inactive account", resolveErr: authz.ErrAccountNotActive, wantErr: authz.ErrAccountNotActive},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			service := NewService(repository,
				func(context.Context, string, authz.ReadOperation) (string, error) {
					if test.resolveErr != nil {
						return "", test.resolveErr
					}
					return "user-id", nil
				},
				func(context.Context, string, string) error { return test.membershipErr },
			)
			userID, err := service.ResolveUser(context.Background(), "subject", authz.TransactionsWallet)
			if test.resolveErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("ResolveUser() error = %v, want %v", err, test.wantErr)
				}
			} else {
				if err != nil {
					t.Fatalf("ResolveUser() error = %v", err)
				}
				err = service.RequireWalletMember(context.Background(), userID, "wallet-id")
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("RequireWalletMember() error = %v, want %v", err, test.wantErr)
				}
			}
			if repository.called {
				t.Fatal("repository was queried after authorization failed")
			}
		})
	}
}
