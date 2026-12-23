package budgets

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/budgets": {
			Middleware: handler.userMiddleware(authz.BudgetsList),
			MessageKey: "budget.list.retrieved", Handle: handler.list,
			MapError: budgetError("query user budgets"),
		},
		"GET /api/v1/budgets/{id}/detail": {
			Middleware: handler.budgetMiddleware(authz.BudgetDetail),
			MessageKey: "budget.detail.retrieved", Handle: handler.detail,
			MapError: budgetError("calculate budget detail"),
		},
		"GET /api/v1/budgets/wallet/{walletId}": {
			Middleware: handler.walletMiddleware(authz.BudgetsWallet),
			MessageKey: "budget.list.retrieved", Handle: handler.walletBudgets,
			MapError: budgetError("query wallet budgets"),
		},
		"GET /api/v1/budgets/{id}/status": {
			Middleware: handler.budgetMiddleware(authz.BudgetStatus),
			MessageKey: "budget.status.retrieved", Handle: handler.status,
			MapError: budgetError("query owned budget"),
		},
		"GET /api/v1/budgets/wallet/{walletId}/summary": {
			Middleware: handler.walletMiddleware(authz.BudgetWalletSummary),
			MessageKey: "budget.summary.retrieved", Handle: handler.summary,
			MapError: budgetError("query wallet budgets for summary"),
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

func (handler *Handler) budgetMiddleware(operation authz.ReadOperation) []apigw.Middleware {
	middleware := handler.userMiddleware(operation)
	middleware = append(middleware, apigw.ValidatePathUUID("id", "budget id must be a UUID"))
	return append(middleware, func(ctx context.Context, _ apigw.Request, identity apigw.Identity) (apigw.Identity, error) {
		if err := handler.service.RequireBudgetOwner(ctx, identity.UserID, identity.PathID); err != nil {
			return apigw.Identity{}, &accessError{stage: checkBudgetOwnerStage, cause: err}
		}
		return identity, nil
	})
}
