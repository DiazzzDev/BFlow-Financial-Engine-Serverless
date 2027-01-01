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

// NotificationStore is the public type used by this package.
type NotificationStore interface {
	Recipient(context.Context, string) (Recipient, error)
}

// Notification is the public type used by this package.
type Notification struct {
	ID, UserID, Type, Message      string
	WalletName, BudgetLimit, Spent string
	Percentage                     int
}

// Notifier sends notification email effects before the business transaction commits.
type Notifier interface {
	BeforeCommit(context.Context, Notification) error
}
