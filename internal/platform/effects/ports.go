package effects

import (
	"context"
	"time"
)

// Email is the public type used by this package.
type Email struct{ To, Subject, HTML string }

// EmailSender is the public type used by this package.
type EmailSender interface {
	Send(context.Context, Email) error
}

// PushMessage is the public type used by this package.
type PushMessage struct{ NotificationID, Type, Title, Body string }

// PushSender is the public type used by this package.
type PushSender interface {
	Send(context.Context, string, PushMessage) error
}

// ObjectStorage is the public type used by this package.
type ObjectStorage interface {
	PresignUpload(context.Context, string, string, time.Duration) (PresignedRequest, error)
	PresignDownload(context.Context, string, string, time.Duration) (PresignedRequest, error)
}

// PresignedRequest is the public type used by this package.
type PresignedRequest struct {
	URL    string
	Method string
}

// CognitoAdmin is the public type used by this package.
type CognitoAdmin interface {
	DeleteUser(context.Context, string) error
	SetPermanentPassword(context.Context, string, string) error
}

// SessionTokens contains the token values returned by a Cognito refresh call.
type SessionTokens struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int32
	HasExpiry    bool
}

// CognitoSession refreshes and revokes user-pool sessions.
type CognitoSession interface {
	RefreshSession(context.Context, string, string) (SessionTokens, error)
	RevokeSession(context.Context, string, string) error
}

// Recipient is the public type used by this package.
type Recipient struct{ Email, Name, Language string }

// DeviceToken is the public type used by this package.
type DeviceToken struct{ ID, Token string }

// NotificationStore is the public type used by this package.
type NotificationStore interface {
	Recipient(context.Context, string) (Recipient, error)
	EnabledTokens(context.Context, string) ([]DeviceToken, error)
	DisableToken(context.Context, string) error
}

// Notification is the public type used by this package.
type Notification struct {
	ID, UserID, Type, Title, Message string
	WalletName, BudgetLimit, Spent   string
	Percentage                       int
}

// Notifier is the public type used by this package.
type Notifier interface {
	Dispatch(context.Context, Notification) error
}

// BeforeCommitNotifier is the public type used by this package.
type BeforeCommitNotifier interface {
	BeforeCommit(context.Context, Notification) error
}
