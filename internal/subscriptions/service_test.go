package subscriptions

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepository struct {
	user         User
	plan         Plan
	pending      bool
	created      Checkout
	createdID    string
	record       Record
	cancelledAt  time.Time
	accessEndsAt *time.Time
	list         []Item
	current      Current
}

func (repo *fakeRepository) List(context.Context, string) ([]Item, error) { return repo.list, nil }
func (repo *fakeRepository) Current(context.Context, string) (Current, error) {
	return repo.current, nil
}
func (repo *fakeRepository) CheckoutContext(context.Context, string, string) (User, Plan, error) {
	return repo.user, repo.plan, nil
}
func (repo *fakeRepository) HasPending(context.Context, string, string) (bool, error) {
	return repo.pending, nil
}
func (repo *fakeRepository) CreatePending(_ context.Context, _ string, _ Plan, checkout Checkout, _ time.Time) (string, error) {
	repo.created = checkout
	return repo.createdID, nil
}
func (repo *fakeRepository) PortalSubscription(context.Context, string) (Record, error) {
	return repo.record, nil
}
func (repo *fakeRepository) CancelTarget(context.Context, string) (Record, error) {
	return repo.record, nil
}
func (repo *fakeRepository) ApplyCancel(_ context.Context, _ string, now time.Time, end *time.Time) error {
	repo.cancelledAt = now
	repo.accessEndsAt = end
	return nil
}

type fakeProvider struct {
	checkout                                Checkout
	portal                                  string
	err                                     error
	checkoutCalls, cancelCalls, portalCalls int
	lastCustomer, lastSubscription          string
}

func (provider *fakeProvider) CreateCheckout(context.Context, User, Plan) (Checkout, error) {
	provider.checkoutCalls++
	return provider.checkout, provider.err
}
func (provider *fakeProvider) CreatePortal(_ context.Context, id string) (string, error) {
	provider.portalCalls++
	provider.lastCustomer = id
	return provider.portal, provider.err
}
func (provider *fakeProvider) Cancel(_ context.Context, id string) error {
	provider.cancelCalls++
	provider.lastSubscription = id
	return provider.err
}

func TestCheckoutCreatesPolarPendingSubscription(t *testing.T) {
	repo := &fakeRepository{user: User{ID: "user", Email: "user@example.test"}, plan: Plan{ID: "plan", Code: "PRO", BillingPeriod: "MONTHLY"}, createdID: "subscription"}
	provider := &fakeProvider{checkout: Checkout{ID: "checkout", URL: "https://polar.example/checkout"}}
	service := NewService(repo, provider).(*service)
	service.now = func() time.Time { return time.Unix(100, 0) }
	result, err := service.Checkout(context.Background(), "user", "plan")
	if err != nil {
		t.Fatal(err)
	}
	if result["subscriptionId"] != "subscription" || result["checkoutUrl"] != provider.checkout.URL || repo.created.ID != "checkout" || provider.checkoutCalls != 1 {
		t.Fatalf("result=%v saved=%+v calls=%d", result, repo.created, provider.checkoutCalls)
	}
}

func TestCheckoutRejectsDuplicateBeforeProviderCall(t *testing.T) {
	repo := &fakeRepository{pending: true, plan: Plan{ID: "plan"}}
	provider := &fakeProvider{}
	service := NewService(repo, provider)
	if _, err := service.Checkout(context.Background(), "user", "plan"); !errors.Is(err, ErrAlreadyPending) {
		t.Fatalf("Checkout error=%v, want duplicate conflict", err)
	}
	if provider.checkoutCalls != 0 {
		t.Fatalf("Polar checkout calls=%d, want 0", provider.checkoutCalls)
	}
}

func TestPortalReportsUnlinkedPolarCustomer(t *testing.T) {
	provider := &fakeProvider{}
	service := NewService(&fakeRepository{}, provider)
	if _, err := service.Portal(context.Background(), "user"); !errors.Is(err, ErrCustomerUnlinked) {
		t.Fatalf("Portal error=%v, want unlinked Polar customer", err)
	}
	if provider.portalCalls != 0 {
		t.Fatalf("Polar portal calls=%d, want 0", provider.portalCalls)
	}
}

func TestCancelChecksOwnerAndProviderBeforePersisting(t *testing.T) {
	repo := &fakeRepository{record: Record{UserID: "owner", Status: "ACTIVE", PlanCode: "PRO", Provider: "polar", ProviderSubscriptionID: stringPointer("polar-sub")}}
	provider := &fakeProvider{}
	service := NewService(repo, provider)
	if err := service.Cancel(context.Background(), "other", "sub"); !errors.Is(err, ErrNotOwned) {
		t.Fatalf("Cancel error=%v, want ownership error", err)
	}
	if provider.cancelCalls != 0 || !repo.cancelledAt.IsZero() {
		t.Fatal("unauthorized cancellation reached Polar or database")
	}
}

func TestCancelPolarSetsNextBillingFromTrialOrPeriodEnd(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	periodEnd := now.Add(30 * time.Hour)
	repo := &fakeRepository{record: Record{UserID: "user", Status: "ACTIVE", PlanCode: "PRO", Provider: "polar", ProviderSubscriptionID: stringPointer("polar-sub"), CurrentPeriodEnd: &periodEnd}}
	provider := &fakeProvider{}
	service := NewService(repo, provider).(*service)
	service.now = func() time.Time { return now }
	if err := service.Cancel(context.Background(), "user", "sub"); err != nil {
		t.Fatal(err)
	}
	if provider.lastSubscription != "polar-sub" || repo.cancelledAt != now || repo.accessEndsAt == nil || !repo.accessEndsAt.Equal(periodEnd) {
		t.Fatalf("provider=%+v updated=%+v accessEnds=%v", provider, repo.cancelledAt, repo.accessEndsAt)
	}
}

func TestCancelRetiredWompiDoesNotCallProvider(t *testing.T) {
	repo := &fakeRepository{record: Record{UserID: "user", Status: "ACTIVE", PlanCode: "PRO", Provider: "wompi"}}
	provider := &fakeProvider{}
	service := NewService(repo, provider)
	if err := service.Cancel(context.Background(), "user", "sub"); !errors.Is(err, ErrProviderUnsupported) {
		t.Fatalf("Cancel error=%v", err)
	}
	if provider.cancelCalls != 0 {
		t.Fatal("retired provider was called")
	}
}

func stringPointer(value string) *string { return &value }
