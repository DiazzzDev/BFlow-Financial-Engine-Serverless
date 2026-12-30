package users

import (
	"context"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// Identity is the public type used by this package.
type Identity struct {
	Subject       string
	Email         string
	Name          string
	Picture       string
	EmailVerified bool
}

// Profile is the public type used by this package.
type Profile struct {
	ID         string   `json:"id"`
	Email      string   `json:"email"`
	Name       *string  `json:"name"`
	PictureURL *string  `json:"pictureUrl"`
	Roles      []string `json:"roles"`
	Status     string   `json:"status"`
	Language   string   `json:"language"`
}

// ProfilePatch is the public type used by this package.
type ProfilePatch struct {
	Email    *string `json:"email"`
	Name     *string `json:"name"`
	Language *string `json:"language"`
}

// Wallet is the public type used by this package.
type Wallet struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Currency     string      `json:"currency"`
	Balance      json.Number `json:"balance"`
	InitialValue json.Number `json:"initialValue"`
	CreatedAt    time.Time   `json:"createdAt"`
	UpdatedAt    *time.Time  `json:"updatedAt"`
	Role         string      `json:"role"`
	Default      bool        `json:"defaultWallet"`
	MemberCount  int         `json:"memberCount"`
}

// Subscription is the public type used by this package.
type Subscription struct {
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

// Plan is the public type used by this package.
type Plan struct {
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

// SyncResponse is the public type used by this package.
type SyncResponse struct {
	ID                     string        `json:"id"`
	Email                  string        `json:"email"`
	Roles                  []string      `json:"roles"`
	IsNewUser              bool          `json:"isNewUser"`
	Subscription           *Subscription `json:"subscription"`
	Plan                   *Plan         `json:"plan"`
	Wallets                []Wallet      `json:"wallets"`
	Profile                Profile       `json:"profile"`
	AccountPendingDeletion bool          `json:"accountPendingDeletion"`
	DeletionDaysRemaining  *int64        `json:"deletionDaysRemaining"`
}

// Repository is the public type used by this package.
type Repository interface {
	Sync(context.Context, Identity) (string, bool, error)
	SyncResponse(context.Context, string, bool) (any, error)
	Profile(context.Context, string, bool) (Profile, error)
	UpdateProfile(context.Context, string, ProfilePatch) (Profile, error)
}
