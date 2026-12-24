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

type WalletWriteRepository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	Create(context.Context, string, WalletCreateInput) (Wallet, error)
	Update(context.Context, string, string, WalletUpdateInput) (Wallet, error)
	SetOpeningBalance(context.Context, string, string, money.Decimal) (Wallet, error)
	SetDefault(context.Context, string, string) error
	Delete(context.Context, string, string) error
	RemoveMember(context.Context, string, string, string, bool) error
	RecordAudit(context.Context, string, string, string, int) error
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
}
