package transactions

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/transactions": {
			Middleware: handler.userMiddleware(authz.TransactionsGlobal),
			MessageKey: "transactionHistory.retrieved",
			Handle:     handler.list,
			MapError:   transactionError("query transaction history"),
		},
		"GET /api/v1/wallets/{walletId}/transactions": {
			Middleware: handler.walletMiddleware(authz.TransactionsWallet),
			MessageKey: "transactionHistory.wallet.retrieved",
			Handle:     handler.list,
			MapError:   transactionError("query wallet transaction history"),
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
	middleware := handler.userMiddleware(operation)
	middleware = append(middleware, apigw.ValidateWalletUUID("walletId", "wallet id must be a UUID"))
	return append(middleware, apigw.RequireWalletMember(func(ctx context.Context, userID, walletID string) error {
		if err := handler.service.RequireWalletMember(ctx, userID, walletID); err != nil {
			return &accessError{stage: checkWalletMembershipStage, cause: err}
		}
		return nil
	}))
}
