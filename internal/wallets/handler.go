package wallets

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type Handler struct {
	service Service
	logger  *slog.Logger
}

func NewHandler(service Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	request := apigw.Normalize(event)
	identity, err := apigw.Chain(
		apigw.RequireMethod(http.MethodGet),
		apigw.RequireClaims(),
	)(ctx, request, apigw.Identity{})
	if err != nil {
		if errors.Is(err, apigw.ErrMethodNotAllowed) {
			return handler.writeError(http.StatusMethodNotAllowed, "Method not allowed", request.Path, "")
		}
		return handler.writeError(http.StatusUnauthorized, "Unauthorized", request.Path, "UNAUTHORIZED")
	}
	route, exists := routes[request.RouteKey]
	if !exists {
		return handler.writeError(http.StatusNotFound, "Endpoint not found", request.Path, "RESOURCE_NOT_FOUND")
	}
	return route(handler, ctx, request, identity)
}

func (handler *Handler) list(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	userID, err := handler.service.ResolveUser(ctx, identity.Cognito.Subject, authz.WalletList)
	if err != nil {
		return handler.authorizationError(request.Path, request.Headers, err)
	}
	values, err := request.QueryValues()
	if err != nil {
		return handler.badRequest(request.Path, err)
	}
	page, err := paging.ParseRequest(values)
	if err != nil {
		return handler.badRequest(request.Path, err)
	}
	filter, err := parseFilter(values)
	if err != nil {
		return handler.badRequest(request.Path, err)
	}
	result, err := handler.service.ListWallets(ctx, userID, filter, page)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "query user wallets", err)
	}
	return handler.success(request.Path, request.Headers, "wallet.list.retrieved",
		paging.NewResponse(result.Items, result.Total, len(result.Items), page))
}

func (handler *Handler) detail(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := handler.walletIdentity(ctx, request, identity, authz.WalletDetail)
	if err != nil {
		return handler.walletAccessError(request.Path, request.Headers, err)
	}
	item, err := handler.service.WalletDetail(ctx, identity.UserID, identity.WalletID)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "load authorized wallet", err)
	}
	return handler.success(request.Path, request.Headers, "wallet.retrieved", item)
}

func (handler *Handler) members(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := handler.walletIdentity(ctx, request, identity, authz.WalletMembers)
	if err != nil {
		return handler.walletAccessError(request.Path, request.Headers, err)
	}
	items, err := handler.service.WalletMembers(ctx, identity.UserID, identity.WalletID)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "query wallet members", err)
	}
	return handler.success(request.Path, request.Headers, "wallet.members.retrieved", items)
}

func (handler *Handler) expenses(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := handler.walletIdentity(ctx, request, identity, authz.WalletExpenses)
	if err != nil {
		return handler.walletAccessError(request.Path, request.Headers, err)
	}
	page, err := parsePage(request)
	if err != nil {
		return handler.badRequest(request.Path, err)
	}
	result, err := handler.service.WalletExpenses(ctx, identity.UserID, identity.WalletID, page)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "query wallet expenses", err)
	}
	data := paging.NewResponse(result.Items, result.Total, len(result.Items), page)
	return handler.success(request.Path, request.Headers, "wallet.expenses.retrieved", data)
}

func (handler *Handler) incomes(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := handler.walletIdentity(ctx, request, identity, authz.WalletIncomes)
	if err != nil {
		return handler.walletAccessError(request.Path, request.Headers, err)
	}
	page, err := parsePage(request)
	if err != nil {
		return handler.badRequest(request.Path, err)
	}
	result, err := handler.service.WalletIncomes(ctx, identity.UserID, identity.WalletID, page)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "query wallet incomes", err)
	}
	data := paging.NewResponse(result.Items, result.Total, len(result.Items), page)
	return handler.success(request.Path, request.Headers, "wallet.incomes.retrieved", data)
}

func (handler *Handler) info(ctx context.Context, request apigw.Request, identity apigw.Identity) (events.APIGatewayV2HTTPResponse, error) {
	identity, err := handler.walletIdentity(ctx, request, identity, authz.WalletInfo)
	if err != nil {
		return handler.walletAccessError(request.Path, request.Headers, err)
	}
	item, err := handler.service.WalletInfo(ctx, identity.UserID, identity.WalletID)
	if err != nil {
		return handler.dataError(request.Path, request.Headers, "query wallet information", err)
	}
	return handler.success(request.Path, request.Headers, "wallet.info.retrieved", item)
}

func (handler *Handler) walletIdentity(ctx context.Context, request apigw.Request, identity apigw.Identity, operation authz.ReadOperation) (apigw.Identity, error) {
	userID, err := handler.service.ResolveUser(ctx, identity.Cognito.Subject, operation)
	if err != nil {
		return apigw.Identity{}, &accessError{stage: resolveUserStage, cause: err}
	}
	identity.UserID = userID
	identity, err = apigw.Chain(apigw.ValidateWalletUUID("id", "wallet id must be a UUID"))(
		ctx, request, identity,
	)
	if err != nil {
		return apigw.Identity{}, &accessError{stage: validateWalletStage, cause: err}
	}
	if err := handler.service.RequireWalletMember(ctx, identity.UserID, identity.WalletID); err != nil {
		return apigw.Identity{}, &accessError{stage: checkWalletMembershipStage, cause: err}
	}
	return identity, nil
}
