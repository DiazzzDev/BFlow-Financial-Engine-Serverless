package readapi

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/jackc/pgx/v5/pgtype"
)

type dashboardBalanceResponse struct {
	Total                     decimalNumber `json:"total"`
	PercentageChangeLastMonth *float64      `json:"percentageChangeLastMonth"`
	MonthIncome               decimalNumber `json:"monthIncome"`
	MonthExpenses             decimalNumber `json:"monthExpenses"`
}

type dashboardAveragesResponse struct {
	AverageIncome                     decimalNumber `json:"averageIncome"`
	IncomePercentageChangeLastMonth   float64       `json:"incomePercentageChangeLastMonth"`
	AverageExpenses                   decimalNumber `json:"averageExpenses"`
	ExpensesPercentageChangeLastMonth float64       `json:"expensesPercentageChangeLastMonth"`
}

type recentActivityResponse struct {
	ID            string        `json:"id"`
	Type          string        `json:"type"`
	Name          string        `json:"name"`
	Description   *string       `json:"description"`
	Date          string        `json:"date"`
	CreatedAt     instantTime   `json:"createdAt"`
	Amount        decimalNumber `json:"amount"`
	Currency      string        `json:"currency"`
	WalletName    string        `json:"walletName"`
	Source        *string       `json:"source"`
	CategoryIcon  *string       `json:"categoryIcon"`
	CategoryColor *string       `json:"categoryColor"`
}

type budgetHealthResponse struct {
	ID           string        `json:"id"`
	DisplayName  string        `json:"displayName"`
	UpdatedAt    instantTime   `json:"updatedAt"`
	Status       string        `json:"status"`
	Currency     string        `json:"currency"`
	BudgetLimit  decimalNumber `json:"budgetLimit"`
	Spent        decimalNumber `json:"spent"`
	Remaining    decimalNumber `json:"remaining"`
	Percentage   int           `json:"percentage"`
	WalletName   *string       `json:"walletName"`
	CategoryName *string       `json:"categoryName"`
}

func (h *Handler) dashboardRoute(ctx context.Context, path string, request events.APIGatewayV2HTTPRequest, subject string) (events.APIGatewayV2HTTPResponse, error, bool) {
	var operation authz.ReadOperation
	switch path {
	case "/api/v1/dashboard/balance":
		operation = authz.DashboardBalance
	case "/api/v1/dashboard/averages":
		operation = authz.DashboardAverages
	case "/api/v1/dashboard/recent-activity":
		operation = authz.DashboardRecent
	case "/api/v1/dashboard/budgets-health":
		operation = authz.DashboardBudgetsHealth
	default:
		return events.APIGatewayV2HTTPResponse{}, nil, false
	}
	userID, err := authz.ResolveUserID(ctx, h.db, subject, operation)
	if err != nil {
		response, responseErr := h.writeAuthzError(err, path, request.Headers)
		return response, responseErr, true
	}
	switch operation {
	case authz.DashboardBalance:
		values, queryErr := requestQuery(request)
		if queryErr != nil {
			response, responseErr := h.badRequest(path, queryErr)
			return response, responseErr, true
		}
		response, responseErr := h.dashboardBalance(ctx, path, userID, values, request.Headers)
		return response, responseErr, true
	case authz.DashboardAverages:
		response, responseErr := h.dashboardAverages(ctx, path, userID, request.Headers)
		return response, responseErr, true
	case authz.DashboardRecent:
		values, queryErr := requestQuery(request)
		if queryErr != nil {
			response, responseErr := h.badRequest(path, queryErr)
			return response, responseErr, true
		}
		response, responseErr := h.dashboardRecent(ctx, path, userID, values, request.Headers)
		return response, responseErr, true
	case authz.DashboardBudgetsHealth:
		response, responseErr := h.dashboardBudgetsHealth(ctx, path, userID, request.Headers)
		return response, responseErr, true
	default:
		return events.APIGatewayV2HTTPResponse{}, nil, false
	}
}

func (h *Handler) dashboardBalance(ctx context.Context, path, userID string, values url.Values, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	walletID, err := optionalUUID(values.Get("walletId"), "walletId")
	if err != nil {
		return h.badRequest(path, err)
	}
	if walletID != nil {
		if err := authz.RequireWalletMember(ctx, h.db, userID, *walletID); err != nil {
			if errors.Is(err, authz.ErrWalletMembership) {
				return h.walletDenied(path, headers, true)
			}
			return h.internalError(path, "check dashboard wallet membership", err)
		}
	}
	var total decimalNumber
	if err := h.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(w.balance), 0)::text
		FROM wallets w
		JOIN wallet_users wu ON wu.wallet_id = w.id
		WHERE wu.user_id = $1::uuid
		  AND ($2::uuid IS NULL OR w.id = $2::uuid)
	`, userID, walletID).Scan(&total); err != nil {
		return h.internalError(path, "sum dashboard balances", err)
	}
	if total == "" {
		total = "0"
	}
	start, today, err := businessMonthRange()
	if err != nil {
		return h.internalError(path, "resolve dashboard business date", err)
	}
	var walletFilter any
	if walletID != nil {
		walletFilter = *walletID
	}
	args := []any{userID, start, today, walletFilter}
	income, err := h.dashboardDateTotal(ctx, "incomes", "e", args...)
	if err != nil {
		return h.internalError(path, "sum dashboard monthly income", err)
	}
	expenses, err := h.dashboardDateTotal(ctx, "expenses", "e", args...)
	if err != nil {
		return h.internalError(path, "sum dashboard monthly expenses", err)
	}
	responseData := dashboardBalanceResponse{
		Total: total, MonthIncome: income, MonthExpenses: expenses,
	}
	if walletID == nil {
		previous := new(big.Rat)
		current, err := decimalRat(total)
		if err != nil {
			return h.internalError(path, "parse dashboard balance", err)
		}
		incomeValue, err := decimalRat(income)
		if err != nil {
			return h.internalError(path, "parse dashboard income", err)
		}
		expenseValue, err := decimalRat(expenses)
		if err != nil {
			return h.internalError(path, "parse dashboard expenses", err)
		}
		previous.Sub(current, incomeValue)
		previous.Add(previous, expenseValue)
		change := percentageChange(previous, current)
		responseData.PercentageChangeLastMonth = &change
	}
	return h.successLocalized(path, "dashboard.balance.retrieved", responseData, headers)
}

func (h *Handler) dashboardAverages(ctx context.Context, path, userID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	location, startDate, todayDate, err := yearAndMonthRanges()
	if err != nil {
		return h.internalError(path, "resolve dashboard business date", err)
	}
	startLastMonth := startDate.AddDate(0, -1, 0)
	endLastMonth := startDate.AddDate(0, 0, -1)
	start := startDate.Format("2006-01-02")
	today := todayDate.Format("2006-01-02")
	lastMonthStart := startLastMonth.Format("2006-01-02")
	lastMonthEnd := endLastMonth.Format("2006-01-02")
	startOfYear := time.Date(todayDate.Year(), time.January, 1, 0, 0, 0, 0, location).Format("2006-01-02")
	var incomeThis, incomeLast, incomeYTD decimalNumber
	var expenseThis, expenseLast, expenseYTD decimalNumber
	if err := h.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $2::date AND $3::date), 0)::text,
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $4::date AND $5::date), 0)::text,
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $6::date AND $3::date), 0)::text
		FROM incomes
		WHERE wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid)
	`, userID, start, today, lastMonthStart, lastMonthEnd, startOfYear).Scan(&incomeThis, &incomeLast, &incomeYTD); err != nil {
		return h.internalError(path, "query dashboard income totals", err)
	}
	if err := h.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $2::date AND $3::date), 0)::text,
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $4::date AND $5::date), 0)::text,
			COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $6::date AND $3::date), 0)::text
		FROM expenses
		WHERE wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid)
	`, userID, start, today, lastMonthStart, lastMonthEnd, startOfYear).Scan(&expenseThis, &expenseLast, &expenseYTD); err != nil {
		return h.internalError(path, "query dashboard expense totals", err)
	}
	monthsElapsed := int(todayDate.Month())
	averageIncome, err := roundDecimalHalfEven(incomeYTD, monthsElapsed, 2)
	if err != nil {
		return h.internalError(path, "calculate dashboard income average", err)
	}
	averageExpenses, err := roundDecimalHalfEven(expenseYTD, monthsElapsed, 2)
	if err != nil {
		return h.internalError(path, "calculate dashboard expense average", err)
	}
	incomeChange, err := dashboardPercentageChange(incomeLast, incomeThis)
	if err != nil {
		return h.internalError(path, "calculate dashboard income change", err)
	}
	expenseChange, err := dashboardPercentageChange(expenseLast, expenseThis)
	if err != nil {
		return h.internalError(path, "calculate dashboard expense change", err)
	}
	result := dashboardAveragesResponse{
		AverageIncome: averageIncome, IncomePercentageChangeLastMonth: incomeChange,
		AverageExpenses: averageExpenses, ExpensesPercentageChangeLastMonth: expenseChange,
	}
	return h.successLocalized(path, "dashboard.averages.retrieved", result, headers)
}

func (h *Handler) dashboardRecent(ctx context.Context, path, userID string, values url.Values, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	activityType := values.Get("type")
	if activityType == "" {
		activityType = "ALL"
	}
	if activityType != "ALL" && activityType != "INCOME" && activityType != "EXPENSE" {
		return h.badRequest(path, fmt.Errorf("unsupported activity type %q", activityType))
	}
	limit := 5
	if raw := values.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return h.badRequest(path, fmt.Errorf("limit must be an integer"))
		}
		limit = parsed
	}
	if limit < 1 {
		limit = 1
	} else if limit > 50 {
		limit = 50
	}
	query := strings.TrimSpace(values.Get("query"))
	if len([]rune(query)) > 100 {
		query = string([]rune(query)[:100])
	}
	pattern := "%" + strings.ToLower(query) + "%"
	rows, err := h.db.Query(ctx, `
		(
			SELECT e.id::text, 'EXPENSE'::text, e.title, e.description,
			       e.date::text, e.created_at, (-e.amount)::text,
			       w.currency::text, w.name, e.source::text,
			       c.icon, c.color
			FROM expenses e
			JOIN wallet_users wu ON wu.wallet_id = e.wallet_id
			JOIN wallets w ON w.id = e.wallet_id
			LEFT JOIN categories c ON c.id = e.category_id
			WHERE wu.user_id = $1::uuid
			  AND $2::text IN ('ALL', 'EXPENSE')
			  AND (lower(e.title) LIKE $3 OR lower(COALESCE(e.description, '')) LIKE $3)
		)
		UNION ALL
		(
			SELECT i.id::text, 'INCOME'::text, i.title, i.description,
			       i.date::text, i.created_at, i.amount::text,
			       w.currency::text, w.name, i.source::text,
			       c.icon, c.color
			FROM incomes i
			JOIN wallet_users wu ON wu.wallet_id = i.wallet_id
			JOIN wallets w ON w.id = i.wallet_id
			LEFT JOIN categories c ON c.id = i.category_id
			WHERE wu.user_id = $1::uuid
			  AND $2::text IN ('ALL', 'INCOME')
			  AND (lower(i.title) LIKE $3 OR lower(COALESCE(i.description, '')) LIKE $3)
		)
		ORDER BY 5 DESC, 6 DESC, 2 ASC
		LIMIT $4
	`, userID, activityType, pattern, limit)
	if err != nil {
		return h.internalError(path, "query dashboard recent activity", err)
	}
	defer rows.Close()
	items := make([]recentActivityResponse, 0)
	for rows.Next() {
		var item recentActivityResponse
		var description, source, icon, color pgtype.Text
		if err := rows.Scan(&item.ID, &item.Type, &item.Name, &description, &item.Date,
			&item.CreatedAt, &item.Amount, &item.Currency, &item.WalletName,
			&source, &icon, &color); err != nil {
			return h.internalError(path, "scan dashboard recent activity", err)
		}
		item.Description = textPointer(description)
		item.Source = textPointer(source)
		item.CategoryIcon = textPointer(icon)
		item.CategoryColor = textPointer(color)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate dashboard recent activity", err)
	}
	return h.successLocalized(path, "dashboard.recentActivity.retrieved", items, headers)
}

func (h *Handler) dashboardBudgetsHealth(ctx context.Context, path, userID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, budgetRowSelect+`
		WHERE b.user_id = $1::uuid
	`, userID)
	if err != nil {
		return h.internalError(path, "query dashboard budgets health", err)
	}
	defer rows.Close()
	items := make([]budgetHealthResponse, 0)
	for rows.Next() {
		row, err := scanBudgetRow(rows)
		if err != nil {
			return h.internalError(path, "scan dashboard budget health", err)
		}
		budget, err := calculateBudget(row)
		if err != nil {
			return h.internalError(path, "calculate dashboard budget health", err)
		}
		displayName := "Budget"
		switch {
		case row.WalletName != nil && row.CategoryName != nil:
			displayName = *row.WalletName + " · " + *row.CategoryName
		case row.WalletName != nil:
			displayName = *row.WalletName
		case row.CategoryName != nil:
			displayName = *row.CategoryName
		}
		items = append(items, budgetHealthResponse{
			ID: row.ID, DisplayName: displayName, UpdatedAt: instantTime(row.UpdatedAt),
			Status: budget.Status, Currency: row.Currency,
			BudgetLimit: budget.BudgetLimit, Spent: budget.Spent,
			Remaining: budget.Remaining, Percentage: budget.Percentage,
			WalletName: row.WalletName, CategoryName: row.CategoryName,
		})
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate dashboard budget health", err)
	}
	sortBudgetHealth(items)
	if len(items) > 3 {
		items = items[:3]
	}
	return h.successLocalized(path, "dashboard.budgetsHealth.retrieved", items, headers)
}

func (h *Handler) dashboardDateTotal(ctx context.Context, table, alias string, args ...any) (decimalNumber, error) {
	query := fmt.Sprintf(`
		SELECT COALESCE(SUM(%s.amount), 0)::text
		FROM %s %s
		WHERE %s.date BETWEEN $2::date AND $3::date
		  AND %s.wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid)
		  AND ($4::uuid IS NULL OR %s.wallet_id = $4::uuid)
	`, alias, table, alias, alias, alias, alias)
	var total decimalNumber
	if err := h.db.QueryRow(ctx, query, args...).Scan(&total); err != nil {
		return "", err
	}
	if total == "" {
		total = "0"
	}
	return total, nil
}

func businessMonthRange() (string, string, error) {
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		return "", "", err
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	start := today.AddDate(0, 0, 1-today.Day())
	return start.Format("2006-01-02"), today.Format("2006-01-02"), nil
}

func yearAndMonthRanges() (*time.Location, time.Time, time.Time, error) {
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, location)
	return location, start, today, nil
}

func decimalRat(value decimalNumber) (*big.Rat, error) {
	rational, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return nil, fmt.Errorf("invalid decimal amount %q", value)
	}
	return rational, nil
}

func dashboardPercentageChange(previous, current decimalNumber) (float64, error) {
	prev, err := decimalRat(previous)
	if err != nil {
		return 0, err
	}
	curr, err := decimalRat(current)
	if err != nil {
		return 0, err
	}
	return percentageChange(prev, curr), nil
}

func percentageChange(previous, current *big.Rat) float64 {
	if previous.Sign() == 0 {
		if current.Sign() > 0 {
			return 100
		}
		return 0
	}
	delta := new(big.Rat).Sub(current, previous)
	delta.Mul(delta, big.NewRat(100, 1))
	if previous.Sign() < 0 {
		previous = new(big.Rat).Neg(previous)
	}
	delta.Quo(delta, previous)
	factor := big.NewInt(100)
	scaled := new(big.Rat).Mul(delta, new(big.Rat).SetInt(factor))
	rounded := roundRationalHalfEven(scaled)
	result := new(big.Rat).SetFrac(rounded, factor)
	value, _ := result.Float64()
	return value
}

func roundDecimalHalfEven(value decimalNumber, divisor, scale int) (decimalNumber, error) {
	if divisor <= 0 {
		return "", fmt.Errorf("divisor must be positive")
	}
	rational, err := decimalRat(value)
	if err != nil {
		return "", err
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	scaled := new(big.Rat).Mul(rational, new(big.Rat).SetInt(factor))
	scaled.Quo(scaled, big.NewRat(int64(divisor), 1))
	rounded := roundRationalHalfEven(scaled)
	return decimalNumber(new(big.Rat).SetFrac(rounded, factor).FloatString(scale)), nil
}

func roundRationalHalfEven(value *big.Rat) *big.Int {
	quotient := new(big.Int)
	remainder := new(big.Int)
	quotient.QuoRem(value.Num(), value.Denom(), remainder)
	comparison := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1).Cmp(value.Denom())
	if comparison > 0 || (comparison == 0 && quotient.Bit(0) != 0) {
		if value.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	return quotient
}

func sortBudgetHealth(items []budgetHealthResponse) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Percentage != items[j].Percentage {
			return items[i].Percentage > items[j].Percentage
		}
		return time.Time(items[i].UpdatedAt).After(time.Time(items[j].UpdatedAt))
	})
}
