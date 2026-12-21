package readapi

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type budgetResponse struct {
	ID                string            `json:"id"`
	WalletID          *string           `json:"walletId"`
	WalletName        *string           `json:"walletName"`
	CategoryID        *string           `json:"categoryId"`
	CategoryName      *string           `json:"categoryName"`
	Scope             string            `json:"scope"`
	Period            string            `json:"period"`
	StartDate         string            `json:"startDate"`
	BudgetLimit       decimalNumber     `json:"budgetLimit"`
	Spent             decimalNumber     `json:"spent"`
	Remaining         decimalNumber     `json:"remaining"`
	Percentage        int               `json:"percentage"`
	Status            string            `json:"status"`
	ThresholdWarning  int               `json:"thresholdWarning"`
	ThresholdCritical int               `json:"thresholdCritical"`
	CreatedAt         timex.InstantTime `json:"createdAt"`
	UpdatedAt         timex.InstantTime `json:"updatedAt"`
}

type budgetListResponse struct {
	ID                string            `json:"id"`
	WalletID          *string           `json:"walletId"`
	WalletName        *string           `json:"walletName"`
	CategoryID        *string           `json:"categoryId"`
	CategoryName      *string           `json:"categoryName"`
	Scope             string            `json:"scope"`
	Period            string            `json:"period"`
	StartDate         string            `json:"startDate"`
	BudgetLimit       decimalNumber     `json:"budgetLimit"`
	Spent             *decimalNumber    `json:"spent"`
	Remaining         *decimalNumber    `json:"remaining"`
	Percentage        *int              `json:"percentage"`
	Status            string            `json:"status"`
	ThresholdWarning  int               `json:"thresholdWarning"`
	ThresholdCritical int               `json:"thresholdCritical"`
	CreatedAt         timex.InstantTime `json:"createdAt"`
	UpdatedAt         timex.InstantTime `json:"updatedAt"`
}

type budgetDetailResponse struct {
	ID                      string               `json:"id"`
	WalletID                *string              `json:"walletId"`
	WalletName              *string              `json:"walletName"`
	Currency                string               `json:"currency"`
	CategoryID              *string              `json:"categoryId"`
	CategoryName            *string              `json:"categoryName"`
	Scope                   string               `json:"scope"`
	Period                  string               `json:"period"`
	Status                  string               `json:"status"`
	StartDate               string               `json:"startDate"`
	EndDate                 string               `json:"endDate"`
	DaysLeft                int                  `json:"daysLeft"`
	DaysElapsed             int                  `json:"daysElapsed"`
	BudgetLimit             decimalNumber        `json:"budgetLimit"`
	Spent                   decimalNumber        `json:"spent"`
	Remaining               decimalNumber        `json:"remaining"`
	Percentage              float64              `json:"percentage"`
	ThresholdWarning        int                  `json:"thresholdWarning"`
	ThresholdCritical       int                  `json:"thresholdCritical"`
	TransactionCount        int                  `json:"transactionCount"`
	AverageDailySpend       *decimalNumber       `json:"averageDailySpend"`
	ProjectedRemainingSpend *decimalNumber       `json:"projectedRemainingSpend"`
	ProjectedTotal          *decimalNumber       `json:"projectedTotal"`
	SpendingTrend           []spendingTrendPoint `json:"spendingTrend"`
	RecentActivity          []budgetRecentItem   `json:"recentActivity"`
}

type budgetSummaryResponse struct {
	Total          int             `json:"total"`
	OK             int             `json:"ok"`
	Warning        int             `json:"warning"`
	Critical       int             `json:"critical"`
	Exceeded       int             `json:"exceeded"`
	TotalBudget    decimalNumber   `json:"totalBudget"`
	TotalSpent     decimalNumber   `json:"totalSpent"`
	TotalRemaining decimalNumber   `json:"totalRemaining"`
	HighestUsage   *budgetResponse `json:"highestUsage"`
}

type spendingTrendPoint struct {
	DayIndex         int           `json:"dayIndex"`
	Date             string        `json:"date"`
	CumulativeAmount decimalNumber `json:"cumulativeAmount"`
}

type budgetRecentItem struct {
	ID          string        `json:"id"`
	Description string        `json:"description"`
	Date        string        `json:"date"`
	Amount      decimalNumber `json:"amount"`
}

type budgetRow struct {
	ID                string
	WalletID          *string
	WalletName        *string
	CategoryID        *string
	CategoryName      *string
	Scope             string
	Period            string
	StartDate         string
	Amount            decimalNumber
	Currency          string
	ThresholdWarning  int
	ThresholdCritical int
	LastAlertStatus   string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Spent             decimalNumber
}

const budgetRowSelect = `
	SELECT b.id::text, b.wallet_id::text, w.name,
	       b.category_id::text, c.name, b.scope::text, b.period::text,
	       b.start_date::text, b.amount::text, b.currency::text,
	       b.threshold_warning, b.threshold_critical, b.created_at,
	       b.updated_at, b.last_alert_status::text,
	       coalesce((
	           SELECT sum(e.amount)
	           FROM expenses e
	           WHERE e.date BETWEEN b.start_date AND
	               CASE b.period
	                   WHEN 'DAILY' THEN (b.start_date + interval '1 day')::date
	                   WHEN 'WEEKLY' THEN (b.start_date + interval '1 week')::date
	                   WHEN 'MONTHLY' THEN (b.start_date + interval '1 month')::date
	                   WHEN 'YEARLY' THEN (b.start_date + interval '1 year')::date
	               END
	             AND (
	                 (b.scope = 'WALLET' AND e.wallet_id = b.wallet_id)
	                 OR (b.scope = 'WALLET_CATEGORY'
	                     AND e.wallet_id = b.wallet_id
	                     AND e.category_id = b.category_id)
	                 OR (b.scope = 'CATEGORY_GLOBAL'
	                     AND e.category_id = b.category_id
	                     AND e.wallet_id IN (
	                         SELECT wu.wallet_id
	                         FROM wallet_users wu
	                         JOIN wallets budget_wallet ON budget_wallet.id = wu.wallet_id
	                         WHERE wu.user_id = b.user_id
	                           AND budget_wallet.currency = b.currency
	                     ))
	             )
	       ), 0)::text AS spent
	FROM budgets b
	LEFT JOIN wallets w ON w.id = b.wallet_id
	LEFT JOIN categories c ON c.id = b.category_id
`

const budgetListRowSelect = `
	SELECT b.id::text, b.wallet_id::text, w.name,
	       b.category_id::text, c.name, b.scope::text, b.period::text,
	       b.start_date::text, b.amount::text, b.currency::text,
	       b.threshold_warning, b.threshold_critical, b.created_at,
	       b.updated_at, b.last_alert_status::text, NULL::text AS spent
	FROM budgets b
	LEFT JOIN wallets w ON w.id = b.wallet_id
	LEFT JOIN categories c ON c.id = b.category_id
`

func (h *Handler) listBudgets(ctx context.Context, path, userID string, values url.Values, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	page, err := paging.ParseRequest(values)
	if err != nil {
		return h.badRequest(path, err)
	}
	query := strings.TrimSpace(values.Get("query"))
	pattern := "%" + strings.ToLower(query) + "%"
	walletID, err := optionalUUID(values.Get("walletId"), "walletId")
	if err != nil {
		return h.badRequest(path, err)
	}
	categoryID, err := optionalUUID(values.Get("categoryId"), "categoryId")
	if err != nil {
		return h.badRequest(path, err)
	}
	scope, err := optionalEnum(values.Get("scope"), "WALLET", "WALLET_CATEGORY", "CATEGORY_GLOBAL")
	if err != nil {
		return h.badRequest(path, err)
	}
	period, err := optionalEnum(values.Get("period"), "DAILY", "WEEKLY", "MONTHLY", "YEARLY")
	if err != nil {
		return h.badRequest(path, err)
	}
	status, err := optionalEnum(values.Get("status"), "OK", "WARNING", "CRITICAL", "EXCEEDED")
	if err != nil {
		return h.badRequest(path, err)
	}
	filter := `
		WHERE b.user_id = $1::uuid
		  AND ($2::boolean = false OR lower(coalesce(w.name, '')) LIKE $3
		       OR lower(coalesce(c.name, '')) LIKE $3)
		  AND ($4::uuid IS NULL OR b.wallet_id = $4::uuid)
		  AND ($5::uuid IS NULL OR b.category_id = $5::uuid)
		  AND ($6::text IS NULL OR b.scope::text = $6)
		  AND ($7::text IS NULL OR b.period::text = $7)
		  AND ($8::text IS NULL OR b.last_alert_status::text = $8)
	`
	args := []any{userID, query != "", pattern, walletID, categoryID, scope, period, status}
	var total int64
	if err := h.db.QueryRow(ctx, "SELECT count(*) FROM budgets b LEFT JOIN wallets w ON w.id=b.wallet_id LEFT JOIN categories c ON c.id=b.category_id "+filter, args...).Scan(&total); err != nil {
		return h.internalError(path, "count user budgets", err)
	}
	order, err := paging.SQLOrder(page.Sort, budgetSortColumns())
	if err != nil {
		return h.badRequest(path, err)
	}
	queryArgs := append(append([]any(nil), args...), page.Size, page.Number*page.Size)
	rows, err := h.db.Query(ctx, budgetListRowSelect+filter+order+" LIMIT $9 OFFSET $10", queryArgs...)
	if err != nil {
		return h.internalError(path, "query user budgets", err)
	}
	defer rows.Close()
	items := make([]budgetListResponse, 0)
	for rows.Next() {
		row, err := scanBudgetRow(rows)
		if err != nil {
			return h.internalError(path, "scan user budget", err)
		}
		items = append(items, budgetMetadata(row))
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate user budgets", err)
	}
	return h.successLocalized(path, "budget.list.retrieved", paging.NewResponse(items, total, len(items), page), headers)
}

func (h *Handler) budgetsByWallet(ctx context.Context, path, userID, walletID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, budgetRowSelect+`
		WHERE b.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`, walletID, userID)
	if err != nil {
		return h.internalError(path, "query wallet budgets", err)
	}
	defer rows.Close()
	items := make([]budgetResponse, 0)
	for rows.Next() {
		row, err := scanBudgetRow(rows)
		if err != nil {
			return h.internalError(path, "scan wallet budget", err)
		}
		item, err := calculateBudget(row)
		if err != nil {
			return h.internalError(path, "calculate wallet budget", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallet budgets", err)
	}
	return h.successLocalized(path, "budget.list.retrieved", items, headers)
}

func (h *Handler) budgetByID(ctx context.Context, path, userID, budgetID string, detail bool, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	row, err := scanBudgetRow(h.db.QueryRow(ctx, budgetRowSelect+`
		WHERE b.id = $1::uuid AND b.user_id = $2::uuid
	`, budgetID, userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return h.writeError(404, "Budget not found", path, "RESOURCE_NOT_FOUND")
		}
		return h.internalError(path, "query owned budget", err)
	}
	item, err := calculateBudget(row)
	if err != nil {
		return h.internalError(path, "calculate owned budget", err)
	}
	if detail {
		detailed, err := h.budgetDetail(ctx, path, userID, row, item)
		if err != nil {
			return h.internalError(path, "calculate budget detail", err)
		}
		return h.successLocalized(path, "budget.detail.retrieved", detailed, headers)
	}
	return h.successLocalized(path, "budget.status.retrieved", item, headers)
}

func (h *Handler) budgetSummary(ctx context.Context, path, userID, walletID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, budgetRowSelect+`
		WHERE b.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`, walletID, userID)
	if err != nil {
		return h.internalError(path, "query wallet budgets for summary", err)
	}
	defer rows.Close()
	summary := budgetSummaryResponse{TotalBudget: "0", TotalSpent: "0", TotalRemaining: "0"}
	totalBudget := new(big.Rat)
	totalSpent := new(big.Rat)
	var highest *budgetResponse
	for rows.Next() {
		row, err := scanBudgetRow(rows)
		if err != nil {
			return h.internalError(path, "scan budget summary row", err)
		}
		item, err := calculateBudget(row)
		if err != nil {
			return h.internalError(path, "calculate budget summary row", err)
		}
		summary.Total++
		switch item.Status {
		case "OK":
			summary.OK++
		case "WARNING":
			summary.Warning++
		case "CRITICAL":
			summary.Critical++
		case "EXCEEDED":
			summary.Exceeded++
		}
		if err := addDecimal(totalBudget, item.BudgetLimit); err != nil {
			return h.internalError(path, "sum wallet budget limits", err)
		}
		if err := addDecimal(totalSpent, item.Spent); err != nil {
			return h.internalError(path, "sum wallet budget spend", err)
		}
		if highest == nil || item.Percentage > highest.Percentage {
			copy := item
			highest = &copy
		}
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallet budgets for summary", err)
	}
	summary.TotalBudget = decimalNumber(totalBudget.FloatString(2))
	summary.TotalSpent = decimalNumber(totalSpent.FloatString(2))
	summary.TotalRemaining = decimalNumber(new(big.Rat).Sub(totalBudget, totalSpent).FloatString(2))
	summary.HighestUsage = highest
	return h.successLocalized(path, "budget.summary.retrieved", summary, headers)
}

func scanBudgetRow(row interface{ Scan(...any) error }) (budgetRow, error) {
	var item budgetRow
	var walletID, walletName, categoryID, categoryName pgtype.Text
	err := row.Scan(
		&item.ID, &walletID, &walletName, &categoryID, &categoryName,
		&item.Scope, &item.Period, &item.StartDate, &item.Amount,
		&item.Currency, &item.ThresholdWarning, &item.ThresholdCritical,
		&item.CreatedAt, &item.UpdatedAt, &item.LastAlertStatus, &item.Spent,
	)
	if err != nil {
		return budgetRow{}, err
	}
	item.WalletID = textPointer(walletID)
	item.WalletName = textPointer(walletName)
	item.CategoryID = textPointer(categoryID)
	item.CategoryName = textPointer(categoryName)
	return item, nil
}

func budgetMetadata(row budgetRow) budgetListResponse {
	return budgetListResponse{
		ID: row.ID, WalletID: row.WalletID, WalletName: row.WalletName,
		CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		Scope: row.Scope, Period: row.Period, StartDate: row.StartDate,
		BudgetLimit: row.Amount, Status: row.LastAlertStatus,
		ThresholdWarning: row.ThresholdWarning, ThresholdCritical: row.ThresholdCritical,
		CreatedAt: timex.InstantTime(row.CreatedAt), UpdatedAt: timex.InstantTime(row.UpdatedAt),
	}
}

func calculateBudget(row budgetRow) (budgetResponse, error) {
	amount, ok := new(big.Rat).SetString(string(row.Amount))
	if !ok || amount.Sign() <= 0 {
		return budgetResponse{}, fmt.Errorf("budget %s has a non-positive amount", row.ID)
	}
	spent, ok := new(big.Rat).SetString(string(row.Spent))
	if !ok {
		return budgetResponse{}, fmt.Errorf("budget %s has an invalid spent amount", row.ID)
	}
	percentageScaled := new(big.Rat).Mul(spent, big.NewRat(10000, 1))
	percentageScaled.Quo(percentageScaled, amount)
	roundedPercentage, err := money.RoundToInt(percentageScaled, money.HalfUp)
	if err != nil {
		return budgetResponse{}, fmt.Errorf("round budget percentage: %w", err)
	}
	percentage := roundedPercentage / 100
	remaining := new(big.Rat).Sub(amount, spent)
	if remaining.Sign() < 0 {
		remaining.SetInt64(0)
	}
	status := "OK"
	if percentage >= 100 {
		status = "EXCEEDED"
	} else if percentage >= row.ThresholdCritical {
		status = "CRITICAL"
	} else if percentage >= row.ThresholdWarning {
		status = "WARNING"
	}
	return budgetResponse{
		ID: row.ID, WalletID: row.WalletID, WalletName: row.WalletName,
		CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		Scope: row.Scope, Period: row.Period, StartDate: row.StartDate,
		BudgetLimit: row.Amount, Spent: row.Spent,
		Remaining: decimalNumber(remaining.FloatString(2)), Percentage: percentage,
		Status: status, ThresholdWarning: row.ThresholdWarning,
		ThresholdCritical: row.ThresholdCritical, CreatedAt: timex.InstantTime(row.CreatedAt),
		UpdatedAt: timex.InstantTime(row.UpdatedAt),
	}, nil
}

func addDecimal(total *big.Rat, value decimalNumber) error {
	amount, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return fmt.Errorf("invalid decimal amount %q", value)
	}
	total.Add(total, amount)
	return nil
}

func budgetSortColumns() map[string]string {
	return map[string]string{
		"id": "b.id", "walletid": "b.wallet_id", "period": "b.period",
		"amount": "b.amount", "currency": "b.currency",
		"thresholdwarning":  "b.threshold_warning",
		"thresholdcritical": "b.threshold_critical",
		"startdate":         "b.start_date", "scope": "b.scope",
		"lastalertstatus": "b.last_alert_status", "createdat": "b.created_at",
		"updatedat": "b.updated_at", "wallet.name": "w.name",
		"category.name": "c.name",
	}
}

func optionalUUID(value, name string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	if !validUUID(value) {
		return nil, fmt.Errorf("%s must be a UUID", name)
	}
	return &value, nil
}

func optionalEnum(value string, accepted ...string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	normalized := strings.ToUpper(value)
	for _, option := range accepted {
		if normalized == option {
			return &normalized, nil
		}
	}
	return nil, fmt.Errorf("invalid enum value")
}

func (h *Handler) budgetRoute(ctx context.Context, path string, request events.APIGatewayV2HTTPRequest, subject string) (events.APIGatewayV2HTTPResponse, error, bool) {
	operation, resourceID, resourceKind, matched := parseBudgetRoute(path)
	if !matched {
		return events.APIGatewayV2HTTPResponse{}, nil, false
	}
	userID, err := authz.ResolveUserID(ctx, h.db, subject, operation)
	if err != nil {
		response, responseErr := h.writeAuthzError(err, path, request.Headers)
		return response, responseErr, true
	}
	if resourceKind == "wallet" {
		if !validUUID(resourceID) {
			response, responseErr := h.badRequest(path, fmt.Errorf("wallet id must be a UUID"))
			return response, responseErr, true
		}
		if err := authz.RequireWalletMember(ctx, h.db, userID, resourceID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				response, responseErr := h.writeError(
					http.StatusForbidden,
					"You do not have access to this wallet",
					path,
					"WALLET_ACCESS_DENIED",
				)
				return response, responseErr, true
			}
			response, responseErr := h.internalError(path, "check budget wallet membership", err)
			return response, responseErr, true
		}
		if operation == authz.BudgetsWallet {
			response, responseErr := h.budgetsByWallet(ctx, path, userID, resourceID, request.Headers)
			return response, responseErr, true
		}
		response, responseErr := h.budgetSummary(ctx, path, userID, resourceID, request.Headers)
		return response, responseErr, true
	}
	if operation == authz.BudgetsList {
		values, queryErr := requestQuery(request)
		if queryErr != nil {
			response, responseErr := h.badRequest(path, queryErr)
			return response, responseErr, true
		}
		response, responseErr := h.listBudgets(ctx, path, userID, values, request.Headers)
		return response, responseErr, true
	}
	if !validUUID(resourceID) {
		response, responseErr := h.badRequest(path, fmt.Errorf("budget id must be a UUID"))
		return response, responseErr, true
	}
	if err := authz.RequireBudgetOwner(ctx, h.db, userID, resourceID); err != nil {
		if errors.Is(err, authz.ErrBudgetNotOwned) {
			response, responseErr := h.writeError(404, "Budget not found", path, "RESOURCE_NOT_FOUND")
			return response, responseErr, true
		}
		response, responseErr := h.internalError(path, "check budget ownership", err)
		return response, responseErr, true
	}
	response, responseErr := h.budgetByID(ctx, path, userID, resourceID, operation == authz.BudgetDetail, request.Headers)
	return response, responseErr, true
}

func parseBudgetRoute(path string) (authz.ReadOperation, string, string, bool) {
	if path == "/api/v1/budgets" {
		return authz.BudgetsList, "", "", true
	}
	const walletPrefix = "/api/v1/budgets/wallet/"
	if strings.HasPrefix(path, walletPrefix) {
		value := strings.TrimPrefix(path, walletPrefix)
		if strings.HasSuffix(value, "/summary") {
			return authz.BudgetWalletSummary, strings.TrimSuffix(value, "/summary"), "wallet", true
		}
		if !strings.Contains(value, "/") && value != "" {
			return authz.BudgetsWallet, value, "wallet", true
		}
		return "", "", "", false
	}
	if !strings.HasPrefix(path, "/api/v1/budgets/") {
		return "", "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/budgets/"), "/")
	if len(parts) != 2 || parts[0] == "" {
		return "", "", "", false
	}
	switch parts[1] {
	case "detail":
		return authz.BudgetDetail, parts[0], "budget", true
	case "status":
		return authz.BudgetStatus, parts[0], "budget", true
	default:
		return "", "", "", false
	}
}
