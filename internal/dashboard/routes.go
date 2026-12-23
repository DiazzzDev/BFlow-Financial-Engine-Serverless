package dashboard

import (
	"context"
	"errors"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/dashboard/balance": {
			Middleware: handler.balanceMiddleware(),
			MessageKey: "dashboard.balance.retrieved", Handle: handler.balance,
			MapError: dashboardError,
		},
		"GET /api/v1/dashboard/averages": {
			Middleware: handler.userMiddleware(authz.DashboardAverages),
			MessageKey: "dashboard.averages.retrieved", Handle: handler.averages,
			MapError: dashboardError,
		},
		"GET /api/v1/dashboard/recent-activity": {
			Middleware: handler.userMiddleware(authz.DashboardRecent),
			MessageKey: "dashboard.recentActivity.retrieved", Handle: handler.recent,
			MapError: dashboardError,
		},
		"GET /api/v1/dashboard/budgets-health": {
			Middleware: handler.userMiddleware(authz.DashboardBudgetsHealth),
			MessageKey: "dashboard.budgetsHealth.retrieved", Handle: handler.budgetsHealth,
			MapError: dashboardError,
		},
	}
}

func (handler *Handler) userMiddleware(operation authz.ReadOperation) []apigw.Middleware {
	return []apigw.Middleware{apigw.ResolveUser(string(operation), func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject, operation)
	})}
}

func (handler *Handler) balanceMiddleware() []apigw.Middleware {
	middleware := handler.userMiddleware(authz.DashboardBalance)
	middleware = append(middleware, validateWalletFilter())
	middleware = append(middleware, func(ctx context.Context, _ apigw.Request, identity apigw.Identity) (apigw.Identity, error) {
		if identity.WalletID == "" {
			return identity, nil
		}
		if err := handler.service.RequireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				return apigw.Identity{}, &walletAccessError{cause: err}
			}
			return apigw.Identity{}, httpx.InternalError("check dashboard wallet membership", err)
		}
		return identity, nil
	})
	return middleware
}

func validateWalletFilter() apigw.Middleware {
	return func(ctx context.Context, request apigw.Request, identity apigw.Identity) (apigw.Identity, error) {
		if _, err := request.QueryValues(); err != nil {
			return apigw.Identity{}, httpx.BadRequestError(err)
		}
		return apigw.ValidateQueryUUID("walletId", "walletId must be a UUID")(ctx, request, identity)
	}
}
