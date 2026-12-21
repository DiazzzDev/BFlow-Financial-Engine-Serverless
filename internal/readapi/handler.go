package readapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/claims"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/diazzzdev/bflow-serverless/internal/response"
	"github.com/jackc/pgx/v5/pgtype"
)

type Domain string

const (
	DashboardDomain     Domain = "dashboard"
	WalletsDomain       Domain = "wallets"
	TransactionsDomain  Domain = "transactions"
	BudgetsDomain       Domain = "budgets"
	CategoriesDomain    Domain = "categories"
	NotificationsDomain Domain = "notifications"
)

type Handler struct {
	db     authz.Queryer
	domain Domain
	logger *slog.Logger
}

func NewHandler(db authz.Queryer, domain Domain, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{db: db, domain: domain, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, request events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	path := request.RawPath
	if path == "" {
		path = request.RequestContext.HTTP.Path
	}
	if path == "" {
		path = "/"
	}
	if request.RequestContext.HTTP.Method != http.MethodGet {
		return h.writeError(http.StatusMethodNotAllowed, "Method not allowed", path, "")
	}

	cognito, err := claims.FromHTTPAPI(request)
	if err != nil {
		return h.writeError(http.StatusUnauthorized, "Unauthorized", path, "UNAUTHORIZED")
	}

	switch h.domain {
	case CategoriesDomain:
		if path == "/api/v1/categories" {
			return h.listCategories(ctx, path, request.Headers)
		}
	case DashboardDomain:
		dashboardResponse, dashboardErr, handled := h.dashboardRoute(ctx, path, request, cognito.Subject)
		if handled {
			return dashboardResponse, dashboardErr
		}
	case WalletsDomain:
		operation, walletID, matched := walletRoute(path)
		if !matched {
			break
		}
		userID, resolveErr := authz.ResolveUserID(ctx, h.db, cognito.Subject, operation)
		if resolveErr != nil {
			return h.writeAuthzError(resolveErr, path, request.Headers)
		}
		if operation == authz.WalletList {
			values, queryErr := requestQuery(request)
			if queryErr != nil {
				return h.badRequest(path, queryErr)
			}
			return h.listWallets(ctx, path, userID, values, request.Headers)
		}
		if !validUUID(walletID) {
			return h.badRequest(path, fmt.Errorf("wallet id must be a UUID"))
		}
		if err := authz.RequireWalletMember(ctx, h.db, userID, walletID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				return h.walletDenied(path, request.Headers, false)
			}
			return h.internalError(path, "check wallet membership", err)
		}
		switch operation {
		case authz.WalletDetail:
			return h.walletDetail(ctx, path, userID, walletID, request.Headers)
		case authz.WalletMembers:
			return h.walletMembers(ctx, path, userID, walletID, request.Headers)
		case authz.WalletExpenses, authz.WalletIncomes:
			values, queryErr := requestQuery(request)
			if queryErr != nil {
				return h.badRequest(path, queryErr)
			}
			page, pageErr := paging.ParseRequest(values)
			if pageErr != nil {
				return h.badRequest(path, pageErr)
			}
			if operation == authz.WalletExpenses {
				return h.walletExpenses(ctx, path, userID, walletID, page, request.Headers)
			}
			return h.walletIncomes(ctx, path, userID, walletID, page, request.Headers)
		case authz.WalletInfo:
			return h.walletInfo(ctx, path, userID, walletID, request.Headers)
		}
	case TransactionsDomain:
		transactionResponse, transactionErr, handled := h.transactionRoute(ctx, path, request, cognito.Subject)
		if handled {
			return transactionResponse, transactionErr
		}
	case BudgetsDomain:
		budgetResponse, budgetErr, handled := h.budgetRoute(ctx, path, request, cognito.Subject)
		if handled {
			return budgetResponse, budgetErr
		}
	case NotificationsDomain:
		operation := authz.NotificationsList
		if path == "/api/v1/notifications/unread-count" {
			operation = authz.NotificationsUnread
		} else if path != "/api/v1/notifications" {
			break
		}
		userID, resolveErr := authz.ResolveUserID(ctx, h.db, cognito.Subject, operation)
		if resolveErr != nil {
			return h.writeAuthzError(resolveErr, path, request.Headers)
		}
		if operation == authz.NotificationsUnread {
			return h.unreadNotificationCount(ctx, path, userID, request.Headers)
		}
		return h.listNotifications(ctx, path, userID, request.Headers)
	}

	return h.writeError(http.StatusNotFound, "Endpoint not found", path, "RESOURCE_NOT_FOUND")
}

func (h *Handler) listCategories(ctx context.Context, path string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, `
		SELECT id::text, name, type, icon, color
		FROM categories
	`)
	if err != nil {
		return h.internalError(path, "query categories", err)
	}
	defer rows.Close()

	categories := make([]categoryResponse, 0)
	for rows.Next() {
		var item categoryResponse
		var icon, color pgtype.Text
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &icon, &color); err != nil {
			return h.internalError(path, "scan category", err)
		}
		if icon.Valid {
			item.Icon = &icon.String
		}
		if color.Valid {
			item.Color = &color.String
		}
		categories = append(categories, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate categories", err)
	}

	return h.successLocalized(path, "category.retrieved", categories, headers)
}

type categoryResponse struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Icon  *string `json:"icon"`
	Color *string `json:"color"`
}

type notificationResponse struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Message     string            `json:"message"`
	Type        string            `json:"type"`
	Read        *bool             `json:"read"`
	CreatedAt   timex.InstantTime `json:"createdAt"`
	ReferenceID *string           `json:"referenceId"`
}

func (h *Handler) listNotifications(ctx context.Context, path, userID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, `
		SELECT id::text, title, message, type, "read", created_at,
		       reference_id::text
		FROM notifications
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return h.internalError(path, "query user notifications", err)
	}
	defer rows.Close()

	items := make([]notificationResponse, 0)
	for rows.Next() {
		var item notificationResponse
		var read sql.NullBool
		var referenceID pgtype.Text
		if err := rows.Scan(&item.ID, &item.Title, &item.Message, &item.Type, &read, &item.CreatedAt, &referenceID); err != nil {
			return h.internalError(path, "scan notification", err)
		}
		if read.Valid {
			item.Read = &read.Bool
		}
		if referenceID.Valid {
			item.ReferenceID = &referenceID.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate notifications", err)
	}
	return h.successLocalized(path, "notification.list.retrieved", items, headers)
}

func (h *Handler) unreadNotificationCount(ctx context.Context, path, userID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	var count int64
	if err := h.db.QueryRow(ctx, `
		SELECT count(*)
		FROM notifications
		WHERE user_id = $1::uuid
		  AND "read" = false
	`, userID).Scan(&count); err != nil {
		return h.internalError(path, "count unread notifications", err)
	}
	return h.successLocalized(path, "notification.unreadCount.retrieved", count, headers)
}

func (h *Handler) success(path, message string, data any) (events.APIGatewayV2HTTPResponse, error) {
	return response.JSON(http.StatusOK, response.Success(message, data, path))
}

func (h *Handler) successLocalized(path, key string, data any, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message(key, i18n.Language(headers))
	if err != nil {
		return h.internalError(path, "resolve localized response message", err)
	}
	return h.success(path, message, data)
}

func (h *Handler) writeAuthzError(err error, path string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	switch {
	case errors.Is(err, authz.ErrUserNotFound):
		return h.writeError(http.StatusNotFound, "User not found", path, "RESOURCE_NOT_FOUND")
	case errors.Is(err, authz.ErrAccountNotActive):
		message, messageErr := i18n.Message("user.accountNotActive", i18n.Language(headers))
		if messageErr != nil {
			return h.internalError(path, "resolve localized authorization message", messageErr)
		}
		return h.writeError(http.StatusConflict, message, path, "CONFLICT")
	default:
		return h.internalError(path, "resolve read authorization", err)
	}
}

func (h *Handler) walletDenied(path string, headers map[string]string, walletAccessCode bool) (events.APIGatewayV2HTTPResponse, error) {
	message, err := i18n.Message("wallet.accessDenied", i18n.Language(headers))
	if err != nil {
		return h.internalError(path, "resolve localized wallet authorization message", err)
	}
	code := "FORBIDDEN"
	if walletAccessCode {
		code = "WALLET_ACCESS_DENIED"
	}
	return h.writeError(http.StatusForbidden, message, path, code)
}

func (h *Handler) badRequest(path string, cause error) (events.APIGatewayV2HTTPResponse, error) {
	h.logger.Warn("invalid read API request", "domain", h.domain, "path", path, "error", cause)
	return h.writeError(http.StatusBadRequest, "Bad request", path, "BAD_REQUEST")
}

func (h *Handler) writeError(status int, message, path, code string) (events.APIGatewayV2HTTPResponse, error) {
	return response.JSON(status, response.Error(message, path, code))
}

func (h *Handler) internalError(path, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	h.logger.Error("read API request failed", "domain", h.domain, "operation", operation, "path", path, "error", err)
	return h.writeError(http.StatusInternalServerError, "Internal server error", path, "INTERNAL_SERVER_ERROR")
}

func requestQuery(request events.APIGatewayV2HTTPRequest) (url.Values, error) {
	if request.RawQueryString != "" {
		return url.ParseQuery(request.RawQueryString)
	}
	values := make(url.Values, len(request.QueryStringParameters))
	for key, value := range request.QueryStringParameters {
		values.Set(key, value)
	}
	return values, nil
}

func walletRoute(path string) (authz.ReadOperation, string, bool) {
	if path == "/api/v1/wallets" {
		return authz.WalletList, "", true
	}
	if !strings.HasPrefix(path, "/api/v1/wallets/") {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/wallets/"), "/")
	if len(parts) == 1 && parts[0] != "" {
		return authz.WalletDetail, parts[0], true
	}
	if len(parts) != 2 || parts[0] == "" {
		return "", "", false
	}
	operations := map[string]authz.ReadOperation{
		"info":     authz.WalletInfo,
		"expenses": authz.WalletExpenses,
		"incomes":  authz.WalletIncomes,
		"members":  authz.WalletMembers,
	}
	operation, ok := operations[parts[1]]
	return operation, parts[0], ok
}

func validUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	for i, r := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func queryInt(values url.Values, key string, fallback int) (int, error) {
	raw := values.Get(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return value, nil
}
