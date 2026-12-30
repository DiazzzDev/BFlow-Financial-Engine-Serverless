package wallets

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"unicode"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

// WriteHandler is the public type used by this package.
type WriteHandler struct {
	service    WalletWriteService
	dispatcher apigw.Dispatcher
}

// NewWriteHandler constructs a new WriteHandler.
func NewWriteHandler(service WalletWriteService, logger *slog.Logger) *WriteHandler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &WriteHandler{service: service}
	handler.dispatcher = apigw.Dispatcher{Domain: "wallets-write", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle handles a request using this package.
func (handler *WriteHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *WriteHandler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("wallets.write", func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject)
	})
	walletID := apigw.ValidateWalletUUID("id", "wallet id must be a UUID")
	memberWalletID := apigw.ValidateWalletUUID("walletId", "wallet id must be a UUID")
	memberID := apigw.ValidatePathUUID("memberId", "member id must be a UUID")
	invitationID := apigw.ValidatePathUUID("invitationId", "invitation id must be a UUID")
	return map[string]apigw.Route{
		"POST /api/v1/wallets":                                      {Middleware: []apigw.Middleware{resolve}, MessageKey: "wallet.created", StatusCode: http.StatusCreated, Handle: handler.create, MapError: walletError("create wallet"), After: handler.recordAudit},
		"PATCH /api/v1/wallets/{id}":                                {Middleware: []apigw.Middleware{resolve, walletID}, MessageKey: "wallet.updated", StatusCode: http.StatusCreated, Handle: handler.update, MapError: walletError("update wallet"), After: handler.recordAudit},
		"PUT /api/v1/wallets/{id}/opening-balance":                  {Middleware: []apigw.Middleware{resolve, walletID}, MessageKey: "wallet.openingBalance.updated", Handle: handler.setOpeningBalance, MapError: walletError("update wallet opening balance"), After: handler.recordAudit},
		"PUT /api/v1/wallets/{id}/default":                          {Middleware: []apigw.Middleware{resolve, walletID}, NoContent: true, Handle: handler.setDefault, MapError: walletError("set default wallet"), After: handler.recordAudit},
		"DELETE /api/v1/wallets/{id}":                               {Middleware: []apigw.Middleware{resolve, walletID}, NoContent: true, Handle: handler.delete, MapError: walletError("delete wallet"), After: handler.recordAudit},
		"DELETE /api/v1/wallets/{walletId}/members/{memberId}":      {Middleware: []apigw.Middleware{resolve, memberWalletID, memberID}, MessageKey: "wallet.member.removed", Handle: handler.removeMember, MapError: walletError("remove wallet member"), After: handler.recordAudit},
		"DELETE /api/v1/wallets/{walletId}/members/me":              {Middleware: []apigw.Middleware{resolve, memberWalletID}, MessageKey: "wallet.left", Handle: handler.leaveWallet, MapError: walletError("leave wallet"), After: handler.recordAudit},
		"GET /api/v1/wallets/{walletId}/collaborators/search":       {Middleware: []apigw.Middleware{resolve, memberWalletID}, MessageKey: "wallet.collaborators.retrieved", Handle: handler.searchCollaborators, MapError: walletError("search wallet collaborators")},
		"POST /api/v1/wallets/{walletId}/invitations":               {Middleware: []apigw.Middleware{resolve, memberWalletID}, MessageKey: "wallet.invitation.sent", Handle: handler.invite, MapError: walletError("invite wallet member"), After: handler.recordAudit},
		"GET /api/v1/wallets/{walletId}/invitations/sent":           {Middleware: []apigw.Middleware{resolve, memberWalletID}, MessageKey: "wallet.invitations.sent.retrieved", Handle: handler.sentInvitations, MapError: walletError("list sent invitations")},
		"GET /api/v1/wallets/invitations":                           {Middleware: []apigw.Middleware{resolve}, MessageKey: "wallet.invitations.retrieved", Handle: handler.pendingInvitations, MapError: walletError("list pending invitations")},
		"POST /api/v1/wallets/invitations/{token}/accept":           {Middleware: []apigw.Middleware{resolve}, MessageKey: "wallet.invitation.accepted", Handle: handler.acceptByToken, MapError: walletError("accept wallet invitation"), After: handler.recordAudit},
		"POST /api/v1/wallets/invitations/{token}/reject":           {Middleware: []apigw.Middleware{resolve}, MessageKey: "wallet.invitation.rejected", Handle: handler.rejectByToken, MapError: walletError("reject wallet invitation"), After: handler.recordAudit},
		"POST /api/v1/wallets/invitations/id/{invitationId}/accept": {Middleware: []apigw.Middleware{resolve, invitationID}, MessageKey: "wallet.invitation.accepted", Handle: handler.acceptByID, MapError: walletError("accept wallet invitation"), After: handler.recordAudit},
		"POST /api/v1/wallets/invitations/id/{invitationId}/reject": {Middleware: []apigw.Middleware{resolve, invitationID}, MessageKey: "wallet.invitation.rejected", Handle: handler.rejectByID, MapError: walletError("reject wallet invitation"), After: handler.recordAudit},
		"DELETE /api/v1/wallets/invitations/{invitationId}":         {Middleware: []apigw.Middleware{resolve, invitationID}, MessageKey: "wallet.invitation.canceled", Handle: handler.cancelInvitation, MapError: walletError("cancel wallet invitation"), After: handler.recordAudit},
	}
}

func (handler *WriteHandler) recordAudit(ctx context.Context, request apigw.Request, identity apigw.Identity, status int) error {
	if identity.UserID == "" {
		return nil
	}
	return handler.service.RecordAudit(ctx, identity.UserID, request.Method, request.Path, status)
}

func (handler *WriteHandler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body walletCreateBody
	if err := decodeWalletBody(request, &body); err != nil {
		return nil, err
	}
	if body.Name == nil || body.Currency == nil || body.InitialValue == nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Wallet name, currency, and initial value are required.", nil)
	}
	if amount, ok := new(big.Rat).SetString(body.InitialValue.String()); ok && amount.Sign() < 0 {
		message := "Initial value cannot be negative"
		return nil, httpx.ValidationFailure("initialValue: "+message, []walletFieldError{{Field: "initialValue", Code: "DecimalMin", Message: message}})
	}
	var description *string
	if body.Description != nil {
		value := *body.Description
		description = &value
	}
	return handler.service.Create(ctx, identity.UserID, WalletCreateInput{Name: *body.Name, Description: description, Currency: *body.Currency, InitialValue: money.Decimal(body.InitialValue.String())})
}

type walletFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (handler *WriteHandler) update(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body walletUpdateBody
	if err := decodeWalletBody(request, &body); err != nil {
		return nil, err
	}
	if body.Name == nil || body.Description == nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Wallet name and description are required.", nil)
	}
	updated, err := handler.service.Update(ctx, identity.UserID, identity.WalletID, WalletUpdateInput{Name: *body.Name, Description: *body.Description})
	if errors.Is(err, ErrWalletOwnerOnly) {
		return nil, walletOwnerError(err, request.Headers)
	}
	return updated, err
}

func (handler *WriteHandler) setOpeningBalance(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body walletOpeningBalanceBody
	if err := decodeWalletBody(request, &body); err != nil {
		return nil, err
	}
	if body.Amount == nil {
		message, err := i18n.Message("transaction.amount.required", i18n.Language(request.Headers))
		if err != nil {
			return nil, httpx.InternalError("resolve opening balance validation message", err)
		}
		return nil, httpx.ValidationFailure("amount: "+message, []walletFieldError{{Field: "amount", Code: "transaction.amount.required", Message: message}})
	}
	amount := money.Decimal(body.Amount.String())
	if validationErr := openingBalanceValidation(request.Headers, amount); validationErr != nil {
		return nil, validationErr
	}
	updated, err := handler.service.SetOpeningBalance(ctx, identity.UserID, identity.WalletID, amount)
	if errors.Is(err, ErrWalletOwnerOnly) {
		return nil, walletOwnerError(err, request.Headers)
	}
	return updated, err
}

func openingBalanceValidation(headers map[string]string, amount money.Decimal) error {
	value, ok := new(big.Rat).SetString(string(amount))
	key := ""
	switch {
	case !ok:
		key = "transaction.amount.invalidFormat"
	case value.Sign() < 0:
		key = "transaction.amount.tooSmall"
	case value.Cmp(big.NewRat(1000000000, 1)) > 0:
		key = "transaction.amount.tooLarge"
	case decimalPlaces(amount) > 2:
		key = "transaction.amount.invalidFormat"
	default:
		return nil
	}
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return httpx.InternalError("resolve opening balance validation message", err)
	}
	return httpx.ValidationFailure("amount: "+message, []walletFieldError{{Field: "amount", Code: key, Message: message}})
}

func (handler *WriteHandler) setDefault(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	err := handler.service.SetDefault(ctx, identity.UserID, identity.WalletID)
	if errors.Is(err, ErrWalletOwnerOnly) {
		return nil, walletOwnerError(err, request.Headers)
	}
	return nil, err
}

func walletOwnerError(cause error, headers map[string]string) error {
	return localizedWalletError(cause, headers, http.StatusForbidden, "FORBIDDEN", "wallet.owner.onlyUpdate")
}

func localizedWalletError(cause error, headers map[string]string, status int, code, key string) error {
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return httpx.InternalError("resolve wallet owner message", err)
	}
	return httpx.NewAPIError(status, code, message, cause)
}

func (handler *WriteHandler) delete(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return nil, handler.service.Delete(ctx, identity.UserID, identity.WalletID)
}

func mapWalletMemberError(err error, headers map[string]string) error {
	switch {
	case errors.Is(err, ErrWalletOwnerAction):
		return localizedWalletError(err, headers, http.StatusForbidden, "FORBIDDEN", "wallet.owner.onlyAction")
	case errors.Is(err, ErrWalletOwnerCannotBeRemoved):
		return localizedWalletError(err, headers, http.StatusConflict, "CONFLICT", "wallet.owner.cannotBeRemoved")
	case errors.Is(err, ErrWalletOwnerCannotLeave):
		return localizedWalletError(err, headers, http.StatusConflict, "CONFLICT", "wallet.owner.cannotLeave")
	case errors.Is(err, ErrWalletMemberNotFound):
		return localizedWalletError(err, headers, http.StatusNotFound, "RESOURCE_NOT_FOUND", "wallet.member.notFound")
	case errors.Is(err, ErrWalletNotMember):
		return localizedWalletError(err, headers, http.StatusNotFound, "RESOURCE_NOT_FOUND", "wallet.member.notAMember")
	}
	return err
}

func (handler *WriteHandler) removeMember(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	err := handler.service.RemoveMember(ctx, identity.UserID, identity.WalletID, identity.PathID, false)
	return nil, mapWalletMemberError(err, request.Headers)
}

func (handler *WriteHandler) leaveWallet(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	err := handler.service.RemoveMember(ctx, identity.UserID, identity.WalletID, "", true)
	return nil, mapWalletMemberError(err, request.Headers)
}

func (handler *WriteHandler) searchCollaborators(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.SearchCollaborators(ctx, identity.UserID, identity.WalletID, request.Query.Get("query"))
}
func (handler *WriteHandler) invite(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body struct {
		InvitedEmail string `json:"invitedEmail"`
	}
	if err := decodeWalletBody(request, &body); err != nil {
		return nil, err
	}
	return handler.service.Invite(ctx, identity.UserID, identity.WalletID, body.InvitedEmail)
}
func (handler *WriteHandler) pendingInvitations(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.PendingInvitations(ctx, identity.UserID)
}
func (handler *WriteHandler) sentInvitations(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.SentInvitations(ctx, identity.UserID, identity.WalletID)
}
func (handler *WriteHandler) acceptByToken(ctx context.Context, r apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.RespondInvitation(ctx, identity.UserID, r.PathParameters["token"], "token", true)
}
func (handler *WriteHandler) rejectByToken(ctx context.Context, r apigw.Request, identity apigw.Identity) (any, error) {
	_, err := handler.service.RespondInvitation(ctx, identity.UserID, r.PathParameters["token"], "token", false)
	return nil, err
}
func (handler *WriteHandler) acceptByID(ctx context.Context, r apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.RespondInvitation(ctx, identity.UserID, r.PathParameters["invitationId"], "id", true)
}
func (handler *WriteHandler) rejectByID(ctx context.Context, r apigw.Request, identity apigw.Identity) (any, error) {
	_, err := handler.service.RespondInvitation(ctx, identity.UserID, r.PathParameters["invitationId"], "id", false)
	return nil, err
}
func (handler *WriteHandler) cancelInvitation(ctx context.Context, r apigw.Request, identity apigw.Identity) (any, error) {
	return nil, handler.service.CancelInvitation(ctx, identity.UserID, r.PathParameters["invitationId"])
}

type walletCreateBody struct {
	Name         *string      `json:"name"`
	Description  *string      `json:"description"`
	Currency     *string      `json:"currency"`
	InitialValue *json.Number `json:"initialValue"`
}

type walletUpdateBody struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type walletOpeningBalanceBody struct {
	Amount *json.Number `json:"amount"`
}

func decodeWalletBody(request apigw.Request, value any) error {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return invalidWalletBody(err)
		}
		body = decoded
	}
	if err := json.Unmarshal(body, value); err != nil {
		return invalidWalletBody(err)
	}
	return nil
}

func invalidWalletBody(cause error) error {
	return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "The wallet request body is invalid.", cause)
}

func validWalletDescription(value string) bool {
	if len([]rune(value)) > 255 {
		return false
	}
	for _, char := range strings.TrimSpace(value) {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune(" .,'-()", char) {
			return false
		}
	}
	return true
}
