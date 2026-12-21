package wallets

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func (handler *Handler) routes() map[string]apigw.Route {
	list := handler.userMiddleware(authz.WalletList)
	detail := handler.walletMiddleware(authz.WalletDetail)
	info := handler.walletMiddleware(authz.WalletInfo)
	expenses := handler.walletMiddleware(authz.WalletExpenses)
	incomes := handler.walletMiddleware(authz.WalletIncomes)
	members := handler.walletMiddleware(authz.WalletMembers)
	return map[string]apigw.Route{
		"GET /api/v1/wallets": {
			Middleware: list, MessageKey: "wallet.list.retrieved",
			Handle: handler.list, MapError: walletError("query user wallets"),
		},
		"GET /api/v1/wallets/{id}": {
			Middleware: detail, MessageKey: "wallet.retrieved",
			Handle: handler.detail, MapError: walletError("load authorized wallet"),
		},
		"GET /api/v1/wallets/{id}/info": {
			Middleware: info, MessageKey: "wallet.info.retrieved",
			Handle: handler.info, MapError: walletError("query wallet information"),
		},
		"GET /api/v1/wallets/{id}/expenses": {
			Middleware: expenses, MessageKey: "wallet.expenses.retrieved",
			Handle: handler.expenses, MapError: walletError("query wallet expenses"),
		},
		"GET /api/v1/wallets/{id}/incomes": {
			Middleware: incomes, MessageKey: "wallet.incomes.retrieved",
			Handle: handler.incomes, MapError: walletError("query wallet incomes"),
		},
		"GET /api/v1/wallets/{id}/members": {
			Middleware: members, MessageKey: "wallet.members.retrieved",
			Handle: handler.members, MapError: walletError("query wallet members"),
		},
	}
}

func (handler *Handler) userMiddleware(operation authz.ReadOperation) []apigw.Middleware {
	return []apigw.Middleware{apigw.ResolveUser(string(operation), func(ctx context.Context, subject, _ string) (string, error) {
		userID, err := handler.service.ResolveUser(ctx, subject, operation)
		if err != nil {
			return "", &accessError{stage: resolveUserStage, cause: err}
		}
		return userID, nil
	})}
}

func (handler *Handler) walletMiddleware(operation authz.ReadOperation) []apigw.Middleware {
	return append(
		handler.userMiddleware(operation),
		apigw.ValidateWalletUUID("id", "wallet id must be a UUID"),
		apigw.RequireWalletMember(func(ctx context.Context, userID, walletID string) error {
			if err := handler.service.RequireWalletMember(ctx, userID, walletID); err != nil {
				return &accessError{stage: checkWalletMembershipStage, cause: err}
			}
			return nil
		}),
	)
}
