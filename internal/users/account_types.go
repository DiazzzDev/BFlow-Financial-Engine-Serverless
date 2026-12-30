package users

import (
	"context"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// PictureMetadata identifies the media type stored for a profile picture.
type PictureMetadata struct{ ContentType string }

// PictureContent contains profile picture bytes and their media type.
type PictureContent struct {
	Bytes       []byte
	ContentType string
}

// DeletionUser contains account fields used for deletion and notification.
type DeletionUser struct {
	ID, Email, Name, Language, Status, CognitoSubject string
	DeletionRequestedAt                               *time.Time
}

// ExportProfile is the user profile section of a personal-data export.
type ExportProfile struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      *string   `json:"name"`
	Language  string    `json:"language"`
	Verified  bool      `json:"emailVerified"`
	CreatedAt time.Time `json:"createdAt"`
	Status    string    `json:"status"`
}

// ExportWallet is a wallet membership included in a personal-data export.
type ExportWallet struct {
	ID           string      `json:"walletId"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Currency     string      `json:"currency"`
	Balance      json.Number `json:"balance"`
	InitialValue json.Number `json:"initialValue"`
	Role         string      `json:"role"`
	Default      bool        `json:"defaultWallet"`
	JoinedAt     time.Time   `json:"joinedAt"`
}

// ExportTransaction is a financial transaction included in a personal-data export.
type ExportTransaction struct {
	ID                string      `json:"id"`
	Title             string      `json:"title"`
	Description       *string     `json:"description"`
	Amount            json.Number `json:"amount"`
	Date              string      `json:"date"`
	WalletID          string      `json:"walletId"`
	CategoryID        *string     `json:"categoryId"`
	CategoryName      *string     `json:"categoryName"`
	Source            string      `json:"source"`
	CreatedAt         time.Time   `json:"createdAt"`
	Recurring         *bool       `json:"recurring"`
	RecurrencePattern *string     `json:"recurrencePattern"`
}

// UserDataExport is the versioned personal-data export response.
type UserDataExport struct {
	Format     string              `json:"format"`
	ExportedAt time.Time           `json:"exportedAt"`
	Profile    ExportProfile       `json:"profile"`
	Wallets    []ExportWallet      `json:"wallets"`
	Expenses   []ExportTransaction `json:"expenses"`
	Incomes    []ExportTransaction `json:"incomes"`
}

// AccountRepository stores account pictures, lifecycle state, and export data.
type AccountRepository interface {
	PictureMetadata(context.Context, string) (PictureMetadata, error)
	UpdatePicture(context.Context, string, string) error
	RequestDeletion(context.Context, string, time.Time) (DeletionUser, error)
	CancelDeletion(context.Context, string) (DeletionUser, error)
	ExportUserData(context.Context, string) (UserDataExport, error)
}

// PictureStorage stores and retrieves profile picture objects.
type PictureStorage interface {
	Put(context.Context, string, []byte, string) error
	Download(context.Context, string) ([]byte, string, int64, bool, error)
}

// PictureModerator validates picture names and moderates uploaded bytes.
type PictureModerator interface {
	ValidateFilename(string, string) error
	ModerateBytes(context.Context, []byte, string) error
}

// AccountDeletionMailer sends account deletion request and cancellation emails.
type AccountDeletionMailer interface {
	SendRequested(context.Context, string, string, string, time.Time) error
	SendCancelled(context.Context, string, string, string) error
}

// Dependencies contains optional adapters for account lifecycle operations.
type Dependencies struct {
	Pictures       PictureStorage
	Moderator      PictureModerator
	DeletionMailer AccountDeletionMailer
	BaseURL        string
	AvatarMaxBytes int64
}
