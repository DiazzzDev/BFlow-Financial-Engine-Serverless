package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type service struct {
	repository Repository
	provider   Provider
	now        func() time.Time
}

// NewService creates the application service for subscription API operations.
func NewService(repository Repository, provider Provider) Service {
	return &service{repository: repository, provider: provider, now: time.Now}
}

func (service *service) List(ctx context.Context, userID string) ([]Item, error) {
	return service.repository.List(ctx, userID)
}

func (service *service) Current(ctx context.Context, userID string) (Current, error) {
	return service.repository.Current(ctx, userID)
}

func (service *service) Checkout(ctx context.Context, userID, planID string) (map[string]string, error) {
	user, plan, err := service.repository.CheckoutContext(ctx, userID, planID)
	if err != nil {
		return nil, err
	}
	pending, err := service.repository.HasPending(ctx, userID, plan.ID)
	if err != nil {
		return nil, fmt.Errorf("check pending subscription: %w", err)
	}
	if pending {
		return nil, ErrAlreadyPending
	}
	checkout, err := service.provider.CreateCheckout(ctx, user, plan)
	if err != nil {
		return nil, fmt.Errorf("create Polar checkout: %w", err)
	}
	id, err := service.repository.CreatePending(ctx, userID, plan, checkout, service.now())
	if err != nil {
		return nil, fmt.Errorf("save pending Polar checkout: %w", err)
	}
	return map[string]string{"subscriptionId": id, "checkoutUrl": checkout.URL}, nil
}

func (service *service) Portal(ctx context.Context, userID string) (string, error) {
	record, err := service.repository.PortalSubscription(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrSubscriptionNotFound) {
			return "", ErrNoPolarSubscription
		}
		return "", err
	}
	if record.ProviderCustomerID == nil || strings.TrimSpace(*record.ProviderCustomerID) == "" {
		return "", ErrCustomerUnlinked
	}
	return service.provider.CreatePortal(ctx, *record.ProviderCustomerID)
}

func (service *service) Cancel(ctx context.Context, userID, id string) error {
	record, err := service.repository.CancelTarget(ctx, id)
	if err != nil {
		return err
	}
	if record.UserID != userID {
		return ErrNotOwned
	}
	if record.Status == "CANCELED" {
		return nil
	}
	if record.PlanCode == "FREE" {
		return ErrFreePlan
	}
	if record.Provider != "polar" {
		return ErrProviderUnsupported
	}
	if record.ProviderSubscriptionID == nil || strings.TrimSpace(*record.ProviderSubscriptionID) == "" {
		return ErrProviderUnlinked
	}
	if err := service.provider.Cancel(ctx, *record.ProviderSubscriptionID); err != nil {
		return fmt.Errorf("cancel Polar subscription: %w", err)
	}
	var accessEndsAt *time.Time
	if record.TrialEndsAt != nil && record.TrialEndsAt.After(service.now()) {
		accessEndsAt = record.TrialEndsAt
	} else {
		accessEndsAt = record.CurrentPeriodEnd
	}
	return service.repository.ApplyCancel(ctx, id, service.now(), accessEndsAt)
}
