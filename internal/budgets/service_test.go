package budgets

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type fakeRepository struct {
	listCalled     bool
	budgetCalled   bool
	activityCalled bool
	rows           []Row
	row            Row
	activity       Activity
	err            error
}

func (repository *fakeRepository) List(context.Context, string, Filter, paging.Request) ([]Row, int64, error) {
	repository.listCalled = true
	return repository.rows, int64(len(repository.rows)), repository.err
}

func (repository *fakeRepository) WalletBudgets(context.Context, string, string) ([]Row, error) {
	repository.budgetCalled = true
	return repository.rows, repository.err
}

func (repository *fakeRepository) Budget(context.Context, string, string) (Row, error) {
	repository.budgetCalled = true
	return repository.row, repository.err
}

func (repository *fakeRepository) RequireBudgetOwner(context.Context, string, string) error {
	repository.budgetCalled = true
	return repository.err
}

func (repository *fakeRepository) Activity(context.Context, string, Row, time.Time, time.Time) (Activity, error) {
	repository.activityCalled = true
	return repository.activity, repository.err
}

func TestServiceAuthorizationRejectsNonMemberAndMissingWallet(t *testing.T) {
	tests := []struct {
		name          string
		membershipErr error
	}{
		{name: "not a member", membershipErr: authz.ErrWalletMembership},
		{name: "wallet does not exist", membershipErr: authz.ErrWalletMembership},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			service := NewService(repository,
				func(context.Context, string, authz.ReadOperation) (string, error) { return "user-id", nil },
				func(context.Context, string, string) error { return test.membershipErr },
			)
			if _, err := service.ResolveUser(context.Background(), "subject", authz.BudgetsWallet); err != nil {
				t.Fatalf("ResolveUser() error = %v", err)
			}
			err := service.RequireWalletMember(context.Background(), "user-id", "wallet-id")
			if !errors.Is(err, authz.ErrWalletMembership) {
				t.Fatalf("RequireWalletMember() error = %v, want wallet membership error", err)
			}
			if repository.listCalled || repository.budgetCalled || repository.activityCalled {
				t.Fatal("repository read ran after wallet authorization failed")
			}
		})
	}
}

func TestServiceRejectsInactiveAccountBeforeList(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository,
		func(context.Context, string, authz.ReadOperation) (string, error) {
			return "", authz.ErrAccountNotActive
		},
		func(context.Context, string, string) error { return nil },
	)
	if _, err := service.ResolveUser(context.Background(), "subject", authz.BudgetsList); !errors.Is(err, authz.ErrAccountNotActive) {
		t.Fatalf("ResolveUser() error = %v, want inactive account", err)
	}
	if repository.listCalled {
		t.Fatal("budget list ran for inactive account")
	}
}

func TestServiceListMapsMetadataWithoutComputedAmounts(t *testing.T) {
	repository := &fakeRepository{rows: []Row{{ID: "budget-1", Amount: "25.00", LastAlertStatus: "OK"}}}
	service := NewService(repository, nil, nil)
	got, err := service.List(context.Background(), "user-id", Filter{}, paging.Request{Number: 1, Size: 4})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if !repository.listCalled || got.Total != 1 || len(got.Items) != 1 || got.Items[0].ID != "budget-1" || got.Items[0].Spent != nil {
		t.Fatalf("List() = %+v, repository called=%t", got, repository.listCalled)
	}
}
