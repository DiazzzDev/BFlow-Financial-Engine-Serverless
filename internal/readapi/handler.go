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
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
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
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Message     string      `json:"message"`
	Type        string      `json:"type"`
	Read        *bool       `json:"read"`
	CreatedAt   instantTime `json:"createdAt"`
	ReferenceID *string     `json:"referenceId"`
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
	message, err := localizedMessage(key, requestLanguage(headers))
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
		message, messageErr := localizedMessage("user.accountNotActive", requestLanguage(headers))
		if messageErr != nil {
			return h.internalError(path, "resolve localized authorization message", messageErr)
		}
		return h.writeError(http.StatusConflict, message, path, "CONFLICT")
	default:
		return h.internalError(path, "resolve read authorization", err)
	}
}

func (h *Handler) walletDenied(path string, headers map[string]string, walletAccessCode bool) (events.APIGatewayV2HTTPResponse, error) {
	message, err := localizedMessage("wallet.accessDenied", requestLanguage(headers))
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

func requestLanguage(headers map[string]string) string {
	for key, value := range headers {
		if strings.EqualFold(key, "Accept-Language") {
			bestQuality := -1.0
			language := "es"
			for _, preference := range strings.Split(value, ",") {
				parts := strings.Split(preference, ";")
				tag := strings.ToLower(strings.TrimSpace(parts[0]))
				quality := 1.0
				for _, parameter := range parts[1:] {
					parameter = strings.TrimSpace(parameter)
					if strings.HasPrefix(parameter, "q=") {
						parsed, err := strconv.ParseFloat(strings.TrimPrefix(parameter, "q="), 64)
						if err != nil || parsed < 0 || parsed > 1 {
							quality = 0
						} else {
							quality = parsed
						}
					}
				}
				candidate := ""
				if strings.HasPrefix(tag, "en") {
					candidate = "en"
				} else if strings.HasPrefix(tag, "es") {
					candidate = "es"
				}
				if candidate != "" && quality > bestQuality {
					language = candidate
					bestQuality = quality
				}
			}
			return language
		}
	}
	return "es"
}

func localizedMessage(key, language string) (string, error) {
	messages := map[string]map[string]string{
		"category.retrieved": {
			"en": "Categories retrieved.",
			"es": "Categorías obtenidas.",
		},
		"notification.list.retrieved": {
			"en": "Notifications retrieved.",
			"es": "Notificaciones obtenidas.",
		},
		"notification.unreadCount.retrieved": {
			"en": "Unread count retrieved.",
			"es": "Conteo de no leídas obtenido.",
		},
		"wallet.list.retrieved": {
			"en": "Wallets retrieved successfully.",
			"es": "Billeteras obtenidas.",
		},
		"wallet.retrieved": {
			"en": "Wallet retrieved successfully.",
			"es": "Billetera obtenida.",
		},
		"wallet.info.retrieved": {
			"en": "Wallet info retrieved successfully.",
			"es": "Información de billetera obtenida.",
		},
		"wallet.expenses.retrieved": {
			"en": "Wallet expenses retrieved successfully.",
			"es": "Gastos de la billetera obtenidos.",
		},
		"wallet.incomes.retrieved": {
			"en": "Wallet incomes retrieved successfully.",
			"es": "Ingresos de la billetera obtenidos.",
		},
		"wallet.members.retrieved": {
			"en": "Wallet members retrieved successfully.",
			"es": "Miembros de la billetera obtenidos.",
		},
		"wallet.accessDenied": {
			"en": "You don''t have access to this wallet.",
			"es": "No tienes acceso a esta billetera.",
		},
		"transactionHistory.retrieved": {
			"en": "Transaction history retrieved successfully.",
			"es": "Historial de transacciones obtenido.",
		},
		"transactionHistory.wallet.retrieved": {
			"en": "Wallet transaction history retrieved successfully.",
			"es": "Historial de transacciones de la billetera obtenido.",
		},
		"budget.list.retrieved": {
			"en": "Budgets retrieved successfully.",
			"es": "Presupuestos obtenidos exitosamente.",
		},
		"budget.detail.retrieved": {
			"en": "Budget detail retrieved successfully.",
			"es": "Detalle de presupuesto obtenido exitosamente.",
		},
		"budget.status.retrieved": {
			"en": "Budget status retrieved successfully.",
			"es": "Estado del presupuesto obtenido exitosamente.",
		},
		"budget.summary.retrieved": {
			"en": "Budget summary retrieved successfully.",
			"es": "Resumen de presupuesto obtenido exitosamente.",
		},
		"dashboard.balance.retrieved": {
			"en": "Balance summary retrieved successfully.",
			"es": "Resumen de saldo obtenido.",
		},
		"dashboard.averages.retrieved": {
			"en": "Averages retrieved successfully.",
			"es": "Promedios obtenidos.",
		},
		"dashboard.recentActivity.retrieved": {
			"en": "Recent activity retrieved successfully.",
			"es": "Actividad reciente obtenida.",
		},
		"dashboard.budgetsHealth.retrieved": {
			"en": "Budgets health retrieved successfully.",
			"es": "Estado de presupuestos obtenido.",
		},
		"user.accountNotActive": {
			"en": "User account is not active.",
			"es": "La cuenta del usuario no está activa.",
		},
	}
	if byLanguage, ok := messages[key]; ok {
		if message, ok := byLanguage[language]; ok {
			return message, nil
		}
	}
	return "", fmt.Errorf("localized message %q is unavailable for language %q", key, language)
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
