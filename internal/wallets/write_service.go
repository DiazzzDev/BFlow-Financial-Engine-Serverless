package wallets

import (
	"context"
	"math/big"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

type walletWriteService struct {
	repository       WalletWriteRepository
	invitationMailer *effects.WalletInvitationMailer
}

// NewWriteService constructs a new WriteService.
func NewWriteService(repository WalletWriteRepository, mailers ...*effects.WalletInvitationMailer) WalletWriteService {
	service := &walletWriteService{repository: repository}
	if len(mailers) > 0 {
		service.invitationMailer = mailers[0]
	}
	return service
}

func (service *walletWriteService) ResolveUser(ctx context.Context, subject string) (string, error) {
	return service.repository.ResolveActiveUser(ctx, subject)
}

func (service *walletWriteService) Create(ctx context.Context, userID string, input WalletCreateInput) (Wallet, error) {
	if err := validateWalletName(input.Name); err != nil {
		return Wallet{}, err
	}
	if input.Currency != "USD" && input.Currency != "EUR" && input.Currency != "MXN" {
		return Wallet{}, httpx.NewAPIError(400, "BAD_REQUEST", "Wallet currency is required.", nil)
	}
	amount, ok := new(big.Rat).SetString(string(input.InitialValue))
	if !ok || amount.Sign() < 0 || amount.Cmp(big.NewRat(1000000000, 1)) > 0 || decimalPlaces(input.InitialValue) > 2 {
		return Wallet{}, httpx.NewAPIError(400, "BAD_REQUEST", "Initial value is invalid.", nil)
	}
	if input.Description != nil && !validWalletDescription(*input.Description) {
		return Wallet{}, httpx.NewAPIError(400, "BAD_REQUEST", "Wallet description contains invalid characters.", nil)
	}
	return service.repository.Create(ctx, userID, input)
}

func (service *walletWriteService) Update(ctx context.Context, userID, walletID string, input WalletUpdateInput) (Wallet, error) {
	if err := validateWalletName(input.Name); err != nil {
		return Wallet{}, err
	}
	if len([]rune(input.Description)) < 3 || !validWalletDescription(input.Description) {
		return Wallet{}, httpx.NewAPIError(400, "BAD_REQUEST", "Wallet description is invalid.", nil)
	}
	return service.repository.Update(ctx, userID, walletID, input)
}

func (service *walletWriteService) SetOpeningBalance(ctx context.Context, userID, walletID string, amount money.Decimal) (Wallet, error) {
	value, ok := new(big.Rat).SetString(string(amount))
	if !ok || value.Sign() < 0 || value.Cmp(big.NewRat(1000000000, 1)) > 0 || decimalPlaces(amount) > 2 {
		return Wallet{}, httpx.NewAPIError(400, "BAD_REQUEST", "Initial value is invalid.", nil)
	}
	return service.repository.SetOpeningBalance(ctx, userID, walletID, amount)
}

func (service *walletWriteService) SetDefault(ctx context.Context, userID, walletID string) error {
	return service.repository.SetDefault(ctx, userID, walletID)
}

func (service *walletWriteService) Delete(ctx context.Context, userID, walletID string) error {
	return service.repository.Delete(ctx, userID, walletID)
}

func (service *walletWriteService) RemoveMember(ctx context.Context, userID, walletID, memberID string, leave bool) error {
	return service.repository.RemoveMember(ctx, userID, walletID, memberID, leave)
}

func (service *walletWriteService) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	return service.repository.RecordAudit(ctx, userID, method, path, status)
}

func (service *walletWriteService) SearchCollaborators(ctx context.Context, uid, wid, q string) ([]Collaborator, error) {
	return service.repository.SearchCollaborators(ctx, uid, wid, q)
}
func (service *walletWriteService) Invite(ctx context.Context, uid, wid, email string) (Invitation, error) {
	item, err := service.repository.Invite(ctx, uid, wid, email)
	if err != nil {
		return item, err
	}
	if service.invitationMailer != nil {
		err = service.invitationMailer.Send(ctx, item.InvitedEmail, item.InvitedByName, item.WalletName, item.Token, item.ExpiresAt, item.Language)
	}
	if err != nil {
		return item, err
	}
	return item, nil
}
func (service *walletWriteService) PendingInvitations(ctx context.Context, uid string) ([]Invitation, error) {
	return service.repository.PendingInvitations(ctx, uid)
}
func (service *walletWriteService) SentInvitations(ctx context.Context, uid, wid string) ([]Invitation, error) {
	return service.repository.SentInvitations(ctx, uid, wid)
}
func (service *walletWriteService) RespondInvitation(ctx context.Context, uid, key string, byID string, accept bool) (Wallet, error) {
	return service.repository.RespondInvitation(ctx, uid, key, byID, accept)
}
func (service *walletWriteService) CancelInvitation(ctx context.Context, uid, id string) error {
	return service.repository.CancelInvitation(ctx, uid, id)
}

func validateWalletName(value string) error {
	trimmed := strings.TrimSpace(value)
	if len([]rune(trimmed)) < 2 || len([]rune(trimmed)) > 100 {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Wallet name must be between 2 and 100 characters.", nil)
	}
	if !validWalletDescription(trimmed) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Wallet name contains invalid characters.", nil)
	}
	return nil
}

func decimalPlaces(value money.Decimal) int {
	text := string(value)
	point := strings.IndexByte(text, '.')
	if point < 0 {
		return 0
	}
	return len(text) - point - 1
}
