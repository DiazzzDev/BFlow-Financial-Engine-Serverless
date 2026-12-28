package wallets

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

type WalletCreateInput struct {
	Name         string
	Description  *string
	Currency     string
	InitialValue money.Decimal
}

type WalletUpdateInput struct {
	Name        string
	Description string
}

type Invitation struct {
	ID                  string  `json:"id"`
	WalletID            string  `json:"walletId"`
	WalletName          string  `json:"walletName"`
	InvitedEmail        string  `json:"invitedEmail"`
	InvitedByName       string  `json:"invitedByName"`
	InvitedByEmail      string  `json:"invitedByEmail"`
	InvitedByPictureURL *string `json:"invitedByPictureUrl"`
	Status              string  `json:"status"`
	ExpiresAt           string  `json:"expiresAt"`
	CreatedAt           *string `json:"createdAt,omitempty"`
	RespondedAt         *string `json:"respondedAt,omitempty"`
	InvitedUserID       *string `json:"invitedUserId,omitempty"`
	InvitedUserName     *string `json:"invitedUserName,omitempty"`
	Token               string  `json:"-"`
	Language            string  `json:"-"`
}
type Collaborator struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	PictureURL *string `json:"pictureUrl"`
	Status     string  `json:"status"`
}

type WalletWriteRepository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	Create(context.Context, string, WalletCreateInput) (Wallet, error)
	Update(context.Context, string, string, WalletUpdateInput) (Wallet, error)
	SetOpeningBalance(context.Context, string, string, money.Decimal) (Wallet, error)
	SetDefault(context.Context, string, string) error
	Delete(context.Context, string, string) error
	RemoveMember(context.Context, string, string, string, bool) error
	RecordAudit(context.Context, string, string, string, int) error
	SearchCollaborators(context.Context, string, string, string) ([]Collaborator, error)
	Invite(context.Context, string, string, string) (Invitation, error)
	PendingInvitations(context.Context, string) ([]Invitation, error)
	SentInvitations(context.Context, string, string) ([]Invitation, error)
	RespondInvitation(context.Context, string, string, string, bool) (Wallet, error)
	CancelInvitation(context.Context, string, string) error
}

type WalletWriteService interface {
	ResolveUser(context.Context, string) (string, error)
	Create(context.Context, string, WalletCreateInput) (Wallet, error)
	Update(context.Context, string, string, WalletUpdateInput) (Wallet, error)
	SetOpeningBalance(context.Context, string, string, money.Decimal) (Wallet, error)
	SetDefault(context.Context, string, string) error
	Delete(context.Context, string, string) error
	RemoveMember(context.Context, string, string, string, bool) error
	RecordAudit(context.Context, string, string, string, int) error
	SearchCollaborators(context.Context, string, string, string) ([]Collaborator, error)
	Invite(context.Context, string, string, string) (Invitation, error)
	PendingInvitations(context.Context, string) ([]Invitation, error)
	SentInvitations(context.Context, string, string) ([]Invitation, error)
	RespondInvitation(context.Context, string, string, string, bool) (Wallet, error)
	CancelInvitation(context.Context, string, string) error
}
