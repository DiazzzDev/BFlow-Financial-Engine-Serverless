package effects

import (
	"context"
	"time"
)

type Email struct{ To, Subject, HTML string }

type EmailSender interface {
	Send(context.Context, Email) error
}

type PushMessage struct{ NotificationID, Type, Title, Body string }

type PushSender interface {
	Send(context.Context, string, PushMessage) error
}

type ObjectStorage interface {
	PresignUpload(context.Context, string, string, time.Duration) (PresignedRequest, error)
	PresignDownload(context.Context, string, string, time.Duration) (PresignedRequest, error)
}

type PresignedRequest struct {
	URL    string
	Method string
}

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

type Recipient struct{ Email, Name, Language string }
type DeviceToken struct{ ID, Token string }

type NotificationStore interface {
	Recipient(context.Context, string) (Recipient, error)
	EnabledTokens(context.Context, string) ([]DeviceToken, error)
	DisableToken(context.Context, string) error
}

type Notification struct {
	ID, UserID, Type, Title, Message string
	WalletName, BudgetLimit, Spent   string
	Percentage                       int
}

type Notifier interface {
	Dispatch(context.Context, Notification) error
}

type BeforeCommitNotifier interface {
	BeforeCommit(context.Context, Notification) error
}
