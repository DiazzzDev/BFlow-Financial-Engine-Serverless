package subscriptions

import (
	"context"
	"errors"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

var (
	// ErrPlanNotFound indicates that the requested subscription plan does not exist.
	ErrPlanNotFound = errors.New("subscription plan not found")
	// ErrAlreadyPending indicates that the user already has an active or pending subscription.
	ErrAlreadyPending = errors.New("subscription already active or pending")
	// ErrNoCurrent indicates that the user has no active subscription.
	ErrNoCurrent = errors.New("user has no active subscription")
	// ErrSubscriptionNotFound indicates that the requested subscription does not exist.
	ErrSubscriptionNotFound = errors.New("subscription not found")
	// ErrNotOwned indicates that the subscription belongs to another user.
	ErrNotOwned = errors.New("subscription is not owned by the user")
	// ErrFreePlan indicates that a free subscription cannot be canceled.
	ErrFreePlan = errors.New("free subscription cannot be canceled")
	// ErrProviderUnsupported indicates that the subscription uses a retired provider.
	ErrProviderUnsupported = errors.New("subscription provider is retired")
	// ErrProviderUnlinked indicates that the subscription has no linked Polar subscription.
	ErrProviderUnlinked = errors.New("polar subscription is not linked")
	// ErrCustomerUnlinked indicates that the user has no linked Polar customer.
	ErrCustomerUnlinked = errors.New("polar customer is not linked")
	// ErrNoPolarSubscription indicates that the user has no Polar subscription to cancel.
	ErrNoPolarSubscription = errors.New("user has no Polar subscription")
)

// Item is one entry in a user's subscription history.
type Item struct {
	ID                string      `json:"id"`
	PlanName          string      `json:"planName"`
	BillingPeriod     string      `json:"billingPeriod"`
	Provider          string      `json:"provider"`
	Status            string      `json:"status"`
	BillingAmount     json.Number `json:"billingAmount"`
	StartsAt          time.Time   `json:"startsAt"`
	EndsAt            *time.Time  `json:"endsAt"`
	NextBillingAt     *time.Time  `json:"nextBillingAt"`
	TrialEndsAt       *time.Time  `json:"trialEndsAt"`
	CurrentPeriodEnd  *time.Time  `json:"currentPeriodEnd"`
	CancelAtPeriodEnd bool        `json:"cancelAtPeriodEnd"`
}

// Current describes the user's current plan, status, and entitlements.
type Current struct {
	PlanCode          string          `json:"planCode"`
	PlanName          string          `json:"planName"`
	Status            string          `json:"status"`
	Features          map[string]bool `json:"features"`
	Limits            map[string]int  `json:"limits"`
	BillingAmount     json.Number     `json:"billingAmount"`
	BillingPeriod     string          `json:"billingPeriod"`
	TrialEndsAt       *time.Time      `json:"trialEndsAt"`
	CurrentPeriodEnd  *time.Time      `json:"currentPeriodEnd"`
	CancelAtPeriodEnd bool            `json:"cancelAtPeriodEnd"`
}

// User contains the account fields required by subscription providers.
type User struct{ ID, Email string }

// Plan contains the plan fields needed to create a checkout.
type Plan struct{ ID, Code, Name, Price, BillingPeriod string }

// Checkout is the provider checkout identifier and URL.
type Checkout struct{ ID, URL string }

// Record is the persisted subscription state used by provider operations.
type Record struct {
	ID, PlanCode, Provider                     string
	UserID                                     string
	Status                                     string
	ProviderSubscriptionID, ProviderCustomerID *string
	TrialEndsAt, CurrentPeriodEnd              *time.Time
}

// Repository reads and writes subscription state.
type Repository interface {
	List(context.Context, string) ([]Item, error)
	Current(context.Context, string) (Current, error)
	CheckoutContext(context.Context, string, string) (User, Plan, error)
	HasPending(context.Context, string, string) (bool, error)
	CreatePending(context.Context, string, Plan, Checkout, time.Time) (string, error)
	PortalSubscription(context.Context, string) (Record, error)
	CancelTarget(context.Context, string) (Record, error)
	ApplyCancel(context.Context, string, time.Time, *time.Time) error
}

// Provider performs external subscription checkout and cancellation actions.
type Provider interface {
	CreateCheckout(context.Context, User, Plan) (Checkout, error)
	CreatePortal(context.Context, string) (string, error)
	Cancel(context.Context, string) error
}

// Service exposes subscription operations to HTTP handlers.
type Service interface {
	List(context.Context, string) ([]Item, error)
	Current(context.Context, string) (Current, error)
	Checkout(context.Context, string, string) (map[string]string, error)
	Portal(context.Context, string) (string, error)
	Cancel(context.Context, string, string) error
}
