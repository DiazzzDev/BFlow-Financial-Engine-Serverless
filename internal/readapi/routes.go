package readapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type routeHandler func(*Handler, context.Context, apigw.Request, apigw.Identity) (events.APIGatewayV2HTTPResponse, error)

var routeTables = map[Domain]map[string]routeHandler{
	CategoriesDomain: {
		"GET /api/v1/categories": routeCategories,
	},
	DashboardDomain: {
		"GET /api/v1/dashboard/balance":         dashboardRouteHandler(authz.DashboardBalance),
		"GET /api/v1/dashboard/averages":        dashboardRouteHandler(authz.DashboardAverages),
		"GET /api/v1/dashboard/recent-activity": dashboardRouteHandler(authz.DashboardRecent),
		"GET /api/v1/dashboard/budgets-health":  dashboardRouteHandler(authz.DashboardBudgetsHealth),
	},
	WalletsDomain: {
		"GET /api/v1/wallets":               walletRouteHandler(authz.WalletList, ""),
		"GET /api/v1/wallets/{id}":          walletRouteHandler(authz.WalletDetail, "id"),
		"GET /api/v1/wallets/{id}/info":     walletRouteHandler(authz.WalletInfo, "id"),
		"GET /api/v1/wallets/{id}/expenses": walletRouteHandler(authz.WalletExpenses, "id"),
		"GET /api/v1/wallets/{id}/incomes":  walletRouteHandler(authz.WalletIncomes, "id"),
		"GET /api/v1/wallets/{id}/members":  walletRouteHandler(authz.WalletMembers, "id"),
	},
	TransactionsDomain: {
		"GET /api/v1/transactions":                    transactionRouteHandler(false),
		"GET /api/v1/wallets/{walletId}/transactions": transactionRouteHandler(true),
	},
	BudgetsDomain: {
		"GET /api/v1/budgets":                           budgetRouteHandler(authz.BudgetsList, ""),
		"GET /api/v1/budgets/{id}/detail":               budgetRouteHandler(authz.BudgetDetail, "id"),
		"GET /api/v1/budgets/wallet/{walletId}":         budgetRouteHandler(authz.BudgetsWallet, "walletId"),
		"GET /api/v1/budgets/{id}/status":               budgetRouteHandler(authz.BudgetStatus, "id"),
		"GET /api/v1/budgets/wallet/{walletId}/summary": budgetRouteHandler(authz.BudgetWalletSummary, "walletId"),
	},
	NotificationsDomain: {
		"GET /api/v1/notifications":              notificationRouteHandler(authz.NotificationsList),
		"GET /api/v1/notifications/unread-count": notificationRouteHandler(authz.NotificationsUnread),
	},
}

func routeCategories(h *Handler, ctx context.Context, request apigw.Request, _ apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	return h.listCategories(ctx, request.Path, request.Headers)
}

func dashboardRouteHandler(operation authz.ReadOperation) routeHandler {
	return func(h *Handler, ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
		identity, err := h.resolveUser(ctx, request, identity, operation)
		if err != nil {
			return h.writeAuthzError(err, request.Path, request.Headers)
		}
		switch operation {
		case authz.DashboardBalance:
			return h.dashboardBalanceRoute(ctx, request, identity)
		case authz.DashboardRecent:
			values, err := request.QueryValues()
			if err != nil {
				return h.badRequest(request.Path, err)
			}
			return h.dashboardRecent(ctx, request.Path, identity.UserID, values, request.Headers)
		case authz.DashboardAverages:
			return h.dashboardAverages(ctx, request.Path, identity.UserID, request.Headers)
		default:
			return h.dashboardBudgetsHealth(ctx, request.Path, identity.UserID, request.Headers)
		}
	}
}

func (h *Handler) dashboardBalanceRoute(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	_, err := request.QueryValues()
	if err != nil {
		return h.badRequest(request.Path, err)
	}
	identity, err = apigw.Chain(apigw.ValidateQueryUUID("walletId", "walletId must be a UUID"))(
		ctx, request, identity,
	)
	if err != nil {
		return h.badRequest(request.Path, err)
	}
	var walletID *string
	if identity.WalletID != "" {
		if err := h.requireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				return h.walletDenied(request.Path, request.Headers, true)
			}
			return h.internalError(request.Path, "check dashboard wallet membership", err)
		}
		walletID = &identity.WalletID
	}
	return h.dashboardBalance(ctx, request.Path, identity.UserID, walletID, request.Headers)
}

func walletRouteHandler(operation authz.ReadOperation, parameter string) routeHandler {
	return func(h *Handler, ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
		identity, err := h.resolveUser(ctx, request, identity, operation)
		if err != nil {
			return h.writeAuthzError(err, request.Path, request.Headers)
		}
		if operation == authz.WalletList {
			values, err := request.QueryValues()
			if err != nil {
				return h.badRequest(request.Path, err)
			}
			return h.listWallets(ctx, request.Path, identity.UserID, values, request.Headers)
		}
		identity, err = apigw.Chain(apigw.ValidateWalletUUID(parameter, "wallet id must be a UUID"))(
			ctx, request, identity,
		)
		if err != nil {
			return h.badRequest(request.Path, err)
		}
		if err := h.requireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				return h.walletDenied(request.Path, request.Headers, false)
			}
			return h.internalError(request.Path, "check wallet membership", err)
		}
		return h.walletResponse(ctx, request, identity, operation)
	}
}

func (h *Handler) walletResponse(ctx context.Context, request apigw.Request, identity apigw.Identity, operation authz.ReadOperation) (events.APIGatewayV2HTTPResponse, error) {
	switch operation {
	case authz.WalletDetail:
		return h.walletDetail(ctx, request.Path, identity.UserID, identity.WalletID, request.Headers)
	case authz.WalletMembers:
		return h.walletMembers(ctx, request.Path, identity.UserID, identity.WalletID, request.Headers)
	case authz.WalletExpenses, authz.WalletIncomes:
		values, err := request.QueryValues()
		if err != nil {
			return h.badRequest(request.Path, err)
		}
		page, err := paging.ParseRequest(values)
		if err != nil {
			return h.badRequest(request.Path, err)
		}
		if operation == authz.WalletExpenses {
			return h.walletExpenses(ctx, request.Path, identity.UserID, identity.WalletID, page, request.Headers)
		}
		return h.walletIncomes(ctx, request.Path, identity.UserID, identity.WalletID, page, request.Headers)
	default:
		return h.walletInfo(ctx, request.Path, identity.UserID, identity.WalletID, request.Headers)
	}
}

func transactionRouteHandler(walletScoped bool) routeHandler {
	return func(h *Handler, ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
		operation := authz.TransactionsGlobal
		if walletScoped {
			operation = authz.TransactionsWallet
		}
		identity, err := h.resolveUser(ctx, request, identity, operation)
		if err != nil {
			return h.writeAuthzError(err, request.Path, request.Headers)
		}
		if walletScoped {
			identity, err = apigw.Chain(apigw.ValidateWalletUUID("walletId", "wallet id must be a UUID"))(
				ctx, request, identity,
			)
			if err != nil {
				return h.badRequest(request.Path, err)
			}
			if err := h.requireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
				if errors.Is(err, authz.ErrWalletMembership) {
					return h.writeError(http.StatusForbidden, "User does not have access to this wallet", request.Path, "FORBIDDEN")
				}
				return h.internalError(request.Path, "check transaction wallet membership", err)
			}
		}
		values, err := request.QueryValues()
		if err != nil {
			return h.badRequest(request.Path, err)
		}
		page, err := paging.ParseRequest(values)
		if err != nil {
			return h.badRequest(request.Path, err)
		}
		return h.listTransactions(ctx, request.Path, identity.UserID, identity.WalletID, !walletScoped, page, values, request.Headers)
	}
}

func budgetRouteHandler(operation authz.ReadOperation, parameter string) routeHandler {
	return func(h *Handler, ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
		identity, err := h.resolveUser(ctx, request, identity, operation)
		if err != nil {
			return h.writeAuthzError(err, request.Path, request.Headers)
		}
		if operation == authz.BudgetsList {
			values, err := request.QueryValues()
			if err != nil {
				return h.badRequest(request.Path, err)
			}
			return h.listBudgets(ctx, request.Path, identity.UserID, values, request.Headers)
		}
		if operation == authz.BudgetsWallet || operation == authz.BudgetWalletSummary {
			return h.walletBudgetRoute(ctx, request, identity, operation, parameter)
		}
		return h.budgetIDRoute(ctx, request, identity, operation, parameter)
	}
}

func (h *Handler) walletBudgetRoute(ctx context.Context, request apigw.Request, identity apigw.Identity, operation authz.ReadOperation, parameter string) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := apigw.Chain(apigw.ValidateWalletUUID(parameter, "wallet id must be a UUID"))(
		ctx, request, identity,
	)
	if err != nil {
		return h.badRequest(request.Path, err)
	}
	if err := h.requireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
		if errors.Is(err, authz.ErrWalletMembership) {
			return h.writeError(http.StatusForbidden, "You do not have access to this wallet", request.Path, "WALLET_ACCESS_DENIED")
		}
		return h.internalError(request.Path, "check budget wallet membership", err)
	}
	if operation == authz.BudgetsWallet {
		return h.budgetsByWallet(ctx, request.Path, identity.UserID, identity.WalletID, request.Headers)
	}
	return h.budgetSummary(ctx, request.Path, identity.UserID, identity.WalletID, request.Headers)
}

func (h *Handler) budgetIDRoute(ctx context.Context, request apigw.Request, identity apigw.Identity, operation authz.ReadOperation, parameter string) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := apigw.Chain(apigw.ValidatePathUUID(parameter, "budget id must be a UUID"))(
		ctx, request, identity,
	)
	if err != nil {
		return h.badRequest(request.Path, err)
	}
	if err := authz.RequireBudgetOwner(ctx, h.db, identity.UserID, identity.PathID); err != nil {
		if errors.Is(err, authz.ErrBudgetNotOwned) {
			return h.writeError(http.StatusNotFound, "Budget not found", request.Path, "RESOURCE_NOT_FOUND")
		}
		return h.internalError(request.Path, "check budget ownership", err)
	}
	return h.budgetByID(ctx, request.Path, identity.UserID, identity.PathID, operation == authz.BudgetDetail, request.Headers)
}

func notificationRouteHandler(operation authz.ReadOperation) routeHandler {
	return func(h *Handler, ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
		identity, err := h.resolveUser(ctx, request, identity, operation)
		if err != nil {
			return h.writeAuthzError(err, request.Path, request.Headers)
		}
		if operation == authz.NotificationsUnread {
			return h.unreadNotificationCount(ctx, request.Path, identity.UserID, request.Headers)
		}
		return h.listNotifications(ctx, request.Path, identity.UserID, request.Headers)
	}
}

func (h *Handler) resolveUser(ctx context.Context, request apigw.Request, identity apigw.Identity, operation authz.ReadOperation) (apigw.Identity, error) {
	resolve := apigw.ResolveUser(string(operation), func(ctx context.Context, subject, _ string) (string, error) {
		return authz.ResolveUserID(ctx, h.db, subject, operation)
	})
	return apigw.Chain(resolve)(ctx, request, identity)
}

func (h *Handler) requireWalletMember(ctx context.Context, userID, walletID string) error {
	check := func(ctx context.Context, userID, walletID string) error {
		return authz.RequireWalletMember(ctx, h.db, userID, walletID)
	}
	_, err := apigw.Chain(apigw.RequireWalletMember(check))(ctx, apigw.Request{}, apigw.Identity{
		UserID: userID, WalletID: walletID,
	})
	return err
}
