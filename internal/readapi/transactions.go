package readapi

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
	"github.com/jackc/pgx/v5/pgtype"
)

type transactionResponse struct {
	ID                    string            `json:"id"`
	Type                  string            `json:"type"`
	Title                 string            `json:"title"`
	Description           *string           `json:"description"`
	Amount                decimalNumber     `json:"amount"`
	Date                  timex.InstantTime `json:"date"`
	WalletID              string            `json:"walletId"`
	WalletName            string            `json:"walletName"`
	CounterpartWalletID   *string           `json:"counterpartWalletId"`
	CounterpartWalletName *string           `json:"counterpartWalletName"`
	CategoryID            *string           `json:"categoryId"`
	CategoryName          *string           `json:"categoryName"`
	CategoryIcon          *string           `json:"categoryIcon"`
	CategoryColor         *string           `json:"categoryColor"`
	ContributorID         string            `json:"contributorId"`
	ContributorName       *string           `json:"contributorName"`
	ContributorEmail      *string           `json:"contributorEmail"`
	ContributorPictureURL *string           `json:"contributorPictureUrl"`
	Status                *string           `json:"status"`
	Source                *string           `json:"source"`
}

func (h *Handler) transactionRoute(ctx context.Context, path string, request events.APIGatewayV2HTTPRequest, subject string) (events.APIGatewayV2HTTPResponse, error, bool) {
	var operation authz.ReadOperation
	var walletID string
	global := false
	matched := false
	if path == "/api/v1/transactions" {
		operation = authz.TransactionsGlobal
		global = true
		matched = true
	} else {
		walletID, matched = transactionWalletRoute(path)
		if !matched {
			return events.APIGatewayV2HTTPResponse{}, nil, false
		}
		operation = authz.TransactionsWallet
	}

	userID, err := authz.ResolveUserID(ctx, h.db, subject, operation)
	if err != nil {
		response, responseErr := h.writeAuthzError(err, path, request.Headers)
		return response, responseErr, true
	}
	if !global {
		if !validUUID(walletID) {
			response, responseErr := h.badRequest(path, fmt.Errorf("wallet id must be a UUID"))
			return response, responseErr, true
		}
		if err := authz.RequireWalletMember(ctx, h.db, userID, walletID); err != nil {
			if err == authz.ErrWalletMembership {
				response, responseErr := h.writeError(
					http.StatusForbidden,
					"User does not have access to this wallet",
					path,
					"FORBIDDEN",
				)
				return response, responseErr, true
			}
			response, responseErr := h.internalError(path, "check transaction wallet membership", err)
			return response, responseErr, true
		}
	}

	values, err := requestQuery(request)
	if err != nil {
		response, responseErr := h.badRequest(path, err)
		return response, responseErr, true
	}
	page, err := paging.ParseRequest(values)
	if err != nil {
		response, responseErr := h.badRequest(path, err)
		return response, responseErr, true
	}
	response, err := h.listTransactions(ctx, path, userID, walletID, global, page, values, request.Headers)
	return response, err, true
}

func transactionWalletRoute(path string) (string, bool) {
	const prefix = "/api/v1/wallets/"
	const suffix = "/transactions"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return "", false
	}
	walletID := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	if walletID == "" || strings.Contains(walletID, "/") {
		return "", false
	}
	return walletID, true
}

func (h *Handler) listTransactions(ctx context.Context, path, userID, walletID string, global bool, page paging.Request, values url.Values, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	query := strings.TrimSpace(values.Get("query"))
	var transactionType *string
	if value := values.Get("type"); value != "" {
		value = strings.ToUpper(value)
		if value != "INCOME" && value != "EXPENSE" && value != "TRANSFER" {
			return h.badRequest(path, fmt.Errorf("invalid transaction type"))
		}
		transactionType = &value
	}
	contributors, err := uuidQueryList(values["contributorIds"])
	if err != nil {
		return h.badRequest(path, err)
	}
	categories, err := uuidQueryList(values["categoryIds"])
	if err != nil {
		return h.badRequest(path, err)
	}
	var dateFrom, dateTo, dateFromInstant, dateToExclusiveInstant *string
	if global {
		dateFrom, err = dateQueryValue(values.Get("dateFrom"))
		if err != nil {
			return h.badRequest(path, err)
		}
		dateTo, err = dateQueryValue(values.Get("dateTo"))
		if err != nil {
			return h.badRequest(path, err)
		}
		dateFromInstant, err = instantQueryValue(values.Get("dateFromInstant"))
		if err != nil {
			return h.badRequest(path, err)
		}
		dateToExclusiveInstant, err = instantQueryValue(values.Get("dateToExclusiveInstant"))
		if err != nil {
			return h.badRequest(path, err)
		}
	}
	var filterWalletID *string
	if global && values.Get("filterWalletId") != "" {
		value := values.Get("filterWalletId")
		if !validUUID(value) {
			return h.badRequest(path, fmt.Errorf("filterWalletId must be a UUID"))
		}
		filterWalletID = &value
	}
	minimumAmount, err := decimalQueryValue(values.Get("minimumAmount"))
	if err != nil {
		return h.badRequest(path, err)
	}
	maximumAmount, err := decimalQueryValue(values.Get("maximumAmount"))
	if err != nil {
		return h.badRequest(path, err)
	}

	var scopeWalletID *string
	if !global {
		scopeWalletID = &walletID
	}
	queryPattern := "%" + strings.ToUpper(query) + "%"
	var queryPatternParam *string
	if query != "" {
		queryPatternParam = &queryPattern
	}
	var contributorIDsParam *string
	if len(contributors) > 0 {
		value := strings.Join(contributors, ",")
		contributorIDsParam = &value
	}
	var categoryIDsParam *string
	if len(categories) > 0 {
		value := strings.Join(categories, ",")
		categoryIDsParam = &value
	}

	const commonCTE = `
		WITH
		read_filters AS (
			SELECT $1::uuid, $2::uuid, $3::uuid, $4::text, $5::text,
			       $6::boolean, $7::text, $8::boolean, $9::date,
			       $10::date, $11::timestamptz, $12::timestamptz,
			       $13::boolean, $14::text, $15::numeric, $16::numeric
		),
		wallet_scope AS (
			SELECT wallet_id FROM wallet_users
			WHERE user_id = $1::uuid
			  AND ($2::uuid IS NULL OR wallet_id = $2::uuid)
		),
		contributor_wallets AS (
			SELECT wallet_id, user_id FROM expenses
			WHERE wallet_id IN (SELECT wallet_id FROM wallet_scope)
			UNION
			SELECT wallet_id, user_id FROM incomes
			WHERE wallet_id IN (SELECT wallet_id FROM wallet_scope)
			UNION
			SELECT from_wallet_id AS wallet_id, user_id FROM transfer
			WHERE from_wallet_id IN (SELECT wallet_id FROM wallet_scope)
			   OR to_wallet_id IN (SELECT wallet_id FROM wallet_scope)
			UNION
			SELECT to_wallet_id AS wallet_id, user_id FROM transfer
			WHERE from_wallet_id IN (SELECT wallet_id FROM wallet_scope)
			   OR to_wallet_id IN (SELECT wallet_id FROM wallet_scope)
		),
		wallet_contributor_count AS (
			SELECT wallet_id, count(DISTINCT user_id) AS member_count
			FROM contributor_wallets
			GROUP BY wallet_id
		)
	`
	const commonFiltersExpenseIncome = `
		AND ($6::boolean = false OR upper(%s.title) LIKE $5
		     OR upper(%s.description) LIKE $5)
		AND ($8::boolean = false OR %s.user_id = ANY(string_to_array($7, ',')::uuid[]))
		AND ($9::date IS NULL OR %s.date >= $9::date)
		AND ($10::date IS NULL OR %s.date <= $10::date)
		AND ($3::uuid IS NULL OR %s.wallet_id = $3::uuid)
		AND ($13::boolean = false OR %s.category_id = ANY(string_to_array($14, ',')::uuid[]))
		AND ($15::numeric IS NULL OR %s.amount >= $15::numeric)
		AND ($16::numeric IS NULL OR %s.amount <= $16::numeric)
	`
	expenseBranch := `
		SELECT e.id::text AS id, 'EXPENSE'::text AS type, e.title,
		       e.description, -e.amount AS amount,
		       (e.date::timestamp AT TIME ZONE 'UTC') AS txn_date,
		       e.wallet_id::text AS wallet_id, w.name AS wallet_name,
		       NULL::text AS counterpart_wallet_id,
		       NULL::text AS counterpart_wallet_name,
		       e.category_id::text AS category_id, c.name AS category_name,
		       c.icon AS category_icon, c.color AS category_color,
		       e.user_id::text AS contributor_id, u.name AS contributor_name,
		       u.email AS contributor_email, u.picture_url AS contributor_picture_url,
		       wc.member_count, NULL::text AS status, e.source
		FROM expenses e
		JOIN wallet_scope ws ON ws.wallet_id = e.wallet_id
		JOIN wallets w ON w.id = e.wallet_id
		LEFT JOIN categories c ON c.id = e.category_id
		JOIN users u ON u.id = e.user_id
		JOIN wallet_contributor_count wc ON wc.wallet_id = e.wallet_id
		WHERE ($4::text IS NULL OR $4 = 'EXPENSE')
	`
	expenseBranch += fmt.Sprintf(commonFiltersExpenseIncome, "e", "e", "e", "e", "e", "e", "e", "e", "e")
	incomeBranch := `
		SELECT i.id::text AS id, 'INCOME'::text AS type, i.title,
		       i.description, i.amount AS amount,
		       (i.date::timestamp AT TIME ZONE 'UTC') AS txn_date,
		       i.wallet_id::text AS wallet_id, w.name AS wallet_name,
		       NULL::text AS counterpart_wallet_id,
		       NULL::text AS counterpart_wallet_name,
		       i.category_id::text AS category_id, c.name AS category_name,
		       c.icon AS category_icon, c.color AS category_color,
		       i.user_id::text AS contributor_id, u.name AS contributor_name,
		       u.email AS contributor_email, u.picture_url AS contributor_picture_url,
		       wc.member_count, NULL::text AS status, i.source
		FROM incomes i
		JOIN wallet_scope ws ON ws.wallet_id = i.wallet_id
		JOIN wallets w ON w.id = i.wallet_id
		LEFT JOIN categories c ON c.id = i.category_id
		JOIN users u ON u.id = i.user_id
		JOIN wallet_contributor_count wc ON wc.wallet_id = i.wallet_id
		WHERE ($4::text IS NULL OR $4 = 'INCOME')
	`
	incomeBranch += fmt.Sprintf(commonFiltersExpenseIncome, "i", "i", "i", "i", "i", "i", "i", "i", "i")
	transferBranch := `
		SELECT t.id::text AS id, 'TRANSFER'::text AS type,
		       'Transfer'::text AS title, t.description,
		       CASE WHEN $2::uuid IS NULL THEN t.amount
		            WHEN t.to_wallet_id = $2::uuid THEN t.amount
		            ELSE -t.amount END AS amount,
		       (t.created_at::timestamp AT TIME ZONE 'UTC') AS txn_date,
		       t.from_wallet_id::text AS wallet_id, source_wallet.name AS wallet_name,
		       t.to_wallet_id::text AS counterpart_wallet_id,
		       destination_wallet.name AS counterpart_wallet_name,
		       NULL::text AS category_id, NULL::text AS category_name,
		       NULL::text AS category_icon, NULL::text AS category_color,
		       t.user_id::text AS contributor_id, u.name AS contributor_name,
		       u.email AS contributor_email, u.picture_url AS contributor_picture_url,
		       wc.member_count, t.status::text AS status, NULL::text AS source
		FROM transfer t
		JOIN wallets source_wallet ON source_wallet.id = t.from_wallet_id
		JOIN wallets destination_wallet ON destination_wallet.id = t.to_wallet_id
		JOIN users u ON u.id = t.user_id
		JOIN wallet_contributor_count wc ON wc.wallet_id = t.from_wallet_id
		WHERE (t.from_wallet_id IN (SELECT wallet_id FROM wallet_scope)
		       OR t.to_wallet_id IN (SELECT wallet_id FROM wallet_scope))
		  AND ($4::text IS NULL OR $4 = 'TRANSFER')
		  AND ($6::boolean = false OR upper(t.description) LIKE $5)
		  AND ($8::boolean = false OR t.user_id = ANY(string_to_array($7, ',')::uuid[]))
		  AND ($11::timestamptz IS NULL OR t.created_at >= $11::timestamptz)
		  AND ($12::timestamptz IS NULL OR t.created_at < $12::timestamptz)
		  AND ($3::uuid IS NULL OR t.from_wallet_id = $3::uuid)
		  AND ($13::boolean = false)
		  AND ($15::numeric IS NULL OR t.amount >= $15::numeric)
		  AND ($16::numeric IS NULL OR t.amount <= $16::numeric)
	`
	branches := []string{expenseBranch, incomeBranch, transferBranch}
	if transactionType != nil {
		switch *transactionType {
		case "EXPENSE":
			branches = branches[:1]
		case "INCOME":
			branches = branches[1:2]
		case "TRANSFER":
			branches = branches[2:]
		}
	}
	unified := strings.Join(branches, "\nUNION ALL\n")
	args := []any{
		userID, scopeWalletID, filterWalletID, transactionType, queryPatternParam,
		queryPatternParam != nil, contributorIDsParam, contributorIDsParam != nil,
		dateFrom, dateTo, dateFromInstant, dateToExclusiveInstant,
		len(categories) > 0, categoryIDsParam, minimumAmount, maximumAmount,
	}
	sortColumn, sortDirection := transactionSort(page.Sort)
	countQuery := commonCTE + " SELECT count(*) FROM (" + unified + ") unified_rows"
	var total int64
	if err := h.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return h.internalError(path, "count transaction history", err)
	}
	queryArgs := append(append([]any(nil), args...), page.Size, page.Number*page.Size)
	rows, err := h.db.Query(ctx, commonCTE+" SELECT * FROM ("+unified+") unified_rows ORDER BY "+sortColumn+" "+sortDirection+" LIMIT $17 OFFSET $18", queryArgs...)
	if err != nil {
		return h.internalError(path, "query transaction history", err)
	}
	defer rows.Close()
	items := make([]transactionResponse, 0)
	for rows.Next() {
		var item transactionResponse
		var description, counterpartID, counterpartName, categoryID, categoryName, categoryIcon, categoryColor pgtype.Text
		var contributorName, contributorEmail, contributorPicture, status, source pgtype.Text
		var amount decimalNumber
		var memberCount int64
		if err := rows.Scan(
			&item.ID, &item.Type, &item.Title, &description, &amount, &item.Date,
			&item.WalletID, &item.WalletName, &counterpartID, &counterpartName,
			&categoryID, &categoryName, &categoryIcon, &categoryColor,
			&item.ContributorID, &contributorName, &contributorEmail, &contributorPicture,
			&memberCount, &status, &source,
		); err != nil {
			return h.internalError(path, "scan transaction history row", err)
		}
		item.Amount = amount
		item.Description = textPointer(description)
		item.CounterpartWalletID = textPointer(counterpartID)
		item.CounterpartWalletName = textPointer(counterpartName)
		item.CategoryID = textPointer(categoryID)
		item.CategoryName = textPointer(categoryName)
		item.CategoryIcon = textPointer(categoryIcon)
		item.CategoryColor = textPointer(categoryColor)
		item.Status = textPointer(status)
		item.Source = textPointer(source)
		if memberCount > 1 {
			item.ContributorName = textPointer(contributorName)
			item.ContributorEmail = textPointer(contributorEmail)
			item.ContributorPictureURL = textPointer(contributorPicture)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate transaction history", err)
	}
	return h.successLocalized(path, transactionMessageKey(global), paging.NewResponse(items, total, len(items), page), headers)
}

func transactionMessageKey(global bool) string {
	if global {
		return "transactionHistory.retrieved"
	}
	return "transactionHistory.wallet.retrieved"
}

func transactionSort(orders []paging.SortOrder) (string, string) {
	if len(orders) == 0 {
		return "txn_date", "DESC"
	}
	property := strings.ToLower(orders[0].Property)
	if property != "date" && property != "amount" {
		return "txn_date", "DESC"
	}
	direction := "DESC"
	if orders[0].Ascending {
		direction = "ASC"
	}
	if property == "date" {
		property = "txn_date"
	}
	return property, direction
}

func uuidQueryList(values []string) ([]string, error) {
	var result []string
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if !validUUID(item) {
				return nil, fmt.Errorf("query list contains an invalid UUID")
			}
			result = append(result, item)
		}
	}
	return result, nil
}

func dateQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, fmt.Errorf("date must use YYYY-MM-DD")
	}
	normalized := parsed.Format("2006-01-02")
	return &normalized, nil
}

func instantQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, fmt.Errorf("instant must be RFC3339")
	}
	normalized := parsed.UTC().Format(time.RFC3339Nano)
	return &normalized, nil
}

func decimalQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	if _, _, err := big.ParseFloat(value, 10, 256, big.ToNearestEven); err != nil {
		return nil, fmt.Errorf("amount must be numeric")
	}
	if _, err := strconv.ParseFloat(value, 64); err != nil {
		return nil, fmt.Errorf("amount must be finite")
	}
	return &value, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
