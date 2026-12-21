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

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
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
	db     pg.Queryer
	domain Domain
	logger *slog.Logger
}

func NewHandler(db pg.Queryer, domain Domain, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{db: db, domain: domain, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, request events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	normalized := apigw.Normalize(request)
	identity, err := apigw.Chain(
		apigw.RequireMethod(http.MethodGet),
		apigw.RequireClaims(),
	)(ctx, normalized, apigw.Identity{})
	if err != nil {
		if errors.Is(err, apigw.ErrMethodNotAllowed) {
			return h.writeError(http.StatusMethodNotAllowed, "Method not allowed", normalized.Path, "")
		}
		return h.writeError(http.StatusUnauthorized, "Unauthorized", normalized.Path, "UNAUTHORIZED")
	}

	handler, ok := routeTables[h.domain][normalized.RouteKey]
	if ok {
		return handler(h, ctx, normalized, identity)
	}

	return h.writeError(http.StatusNotFound, "Endpoint not found", normalized.Path, "RESOURCE_NOT_FOUND")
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
	return httpx.JSON(http.StatusOK, httpx.Success(message, data, path))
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
	return httpx.JSON(status, httpx.Failure(message, path, code))
}

func (h *Handler) internalError(path, operation string, err error) (events.APIGatewayV2HTTPResponse, error) {
	h.logger.Error("read API request failed", "domain", h.domain, "operation", operation, "path", path, "error", err)
	return h.writeError(http.StatusInternalServerError, "Internal server error", path, "INTERNAL_SERVER_ERROR")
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
