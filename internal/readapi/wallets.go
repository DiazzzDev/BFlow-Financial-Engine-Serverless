package readapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type decimalNumber string

func (value decimalNumber) MarshalJSON() ([]byte, error) {
	if value == "" {
		return []byte("0"), nil
	}
	if _, err := strconv.ParseFloat(string(value), 64); err != nil || !json.Valid([]byte(value)) {
		return nil, fmt.Errorf("marshal invalid SQL numeric %q", value)
	}
	return []byte(value), nil
}

func (value *decimalNumber) Scan(source any) error {
	var text string
	switch typed := source.(type) {
	case string:
		text = typed
	case []byte:
		text = string(typed)
	case nil:
		*value = ""
		return nil
	default:
		return fmt.Errorf("cannot scan SQL numeric from %T", source)
	}
	if _, err := json.Number(text).Float64(); err != nil {
		return fmt.Errorf("scan invalid SQL numeric %q: %w", text, err)
	}
	*value = decimalNumber(text)
	return nil
}

var _ sql.Scanner = (*decimalNumber)(nil)

type walletResponse struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Currency     string        `json:"currency"`
	Balance      decimalNumber `json:"balance"`
	InitialValue decimalNumber `json:"initialValue"`
	CreatedAt    instantTime   `json:"createdAt"`
	UpdatedAt    *instantTime  `json:"updatedAt"`
	Role         string        `json:"role"`
	Default      bool          `json:"defaultWallet"`
	MemberCount  int32         `json:"memberCount"`
}

type walletMemberResponse struct {
	ID         string      `json:"id"`
	Email      string      `json:"email"`
	Name       *string     `json:"name"`
	PictureURL *string     `json:"pictureUrl"`
	Role       string      `json:"role"`
	JoinedAt   instantTime `json:"joinedAt"`
}

type expenseSummaryResponse struct {
	ID                     string        `json:"id"`
	Title                  string        `json:"title"`
	Description            *string       `json:"description"`
	Amount                 decimalNumber `json:"amount"`
	Date                   string        `json:"date"`
	Category               any           `json:"category"`
	Recurring              *bool         `json:"recurring"`
	WalletID               string        `json:"walletId"`
	WalletName             string        `json:"walletName"`
	ContributorID          string        `json:"contributorId"`
	ContributorName        string        `json:"contributorName"`
	Source                 any           `json:"source"`
	CreatedAt              instantTime   `json:"createdAt"`
	EditCount              any           `json:"editCount"`
	CategorizationChanges  any           `json:"categorizationChanges"`
	ConfidenceScore        any           `json:"confidenceScore"`
	RecurrencePattern      any           `json:"recurrencePattern"`
	RecurringTransactionID any           `json:"recurringTransactionId"`
	ReceiptFileID          any           `json:"receiptFileId"`
}

type incomeSummaryResponse struct {
	ID                     string        `json:"id"`
	Title                  string        `json:"title"`
	Description            *string       `json:"description"`
	Amount                 decimalNumber `json:"amount"`
	Date                   string        `json:"date"`
	Category               any           `json:"category"`
	WalletID               string        `json:"walletId"`
	WalletName             string        `json:"walletName"`
	ContributorID          string        `json:"contributorId"`
	ContributorName        string        `json:"contributorName"`
	Source                 any           `json:"source"`
	CreatedAt              instantTime   `json:"createdAt"`
	EditCount              any           `json:"editCount"`
	CategorizationChanges  any           `json:"categorizationChanges"`
	ConfidenceScore        any           `json:"confidenceScore"`
	Recurring              *bool         `json:"recurring"`
	RecurrencePattern      any           `json:"recurrencePattern"`
	RecurringTransactionID any           `json:"recurringTransactionId"`
}

type walletInfoResponse struct {
	LastActivity         *instantTime              `json:"lastActivity"`
	HighestExpense       *string                   `json:"highestExpense"`
	HighestExpenseAmount *decimalNumber            `json:"highestExpenseAmount"`
	ExpensesThisMonth    decimalNumber             `json:"expensesThisMonth"`
	Transactions         int64                     `json:"transactions"`
	InitialValue         decimalNumber             `json:"initialValue"`
	Upcoming             []upcomingTransactionItem `json:"upcoming"`
}

type upcomingTransactionItem struct {
	Title             string        `json:"title"`
	Amount            decimalNumber `json:"amount"`
	Type              string        `json:"type"`
	NextExecutionDate string        `json:"nextExecutionDate"`
}

func (h *Handler) listWallets(ctx context.Context, path, userID string, values url.Values, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	page, err := parsePageRequest(values)
	if err != nil {
		return h.badRequest(path, err)
	}
	query := strings.TrimSpace(values.Get("query"))
	pattern := "%" + strings.ToUpper(query) + "%"
	var role, scope *string
	if value := values.Get("role"); value != "" {
		normalized := strings.ToUpper(value)
		if normalized != "OWNER" && normalized != "MEMBER" {
			return h.badRequest(path, fmt.Errorf("invalid wallet role"))
		}
		role = &normalized
	}
	if value := values.Get("scope"); value != "" {
		normalized := strings.ToUpper(value)
		if normalized != "MINE" && normalized != "SHARED" {
			return h.badRequest(path, fmt.Errorf("invalid wallet scope"))
		}
		scope = &normalized
	}

	filterSQL := `
		FROM wallet_users wu
		JOIN wallets w ON w.id = wu.wallet_id
		WHERE wu.user_id = $1::uuid
		  AND ($2 = '' OR upper(w.name) LIKE $3)
		  AND ($4::text IS NULL OR wu.role::text = $4)
		  AND ($5::text IS NULL
		       OR ($5 = 'MINE' AND (
		            SELECT count(*) FROM wallet_users scoped
		            WHERE scoped.wallet_id = wu.wallet_id
		       ) = 1)
		       OR ($5 = 'SHARED' AND (
		            SELECT count(*) FROM wallet_users scoped
		            WHERE scoped.wallet_id = wu.wallet_id
		       ) > 1))
	`
	var total int64
	if err := h.db.QueryRow(ctx, "SELECT count(*) "+filterSQL, userID, query, pattern, role, scope).Scan(&total); err != nil {
		return h.internalError(path, "count user wallets", err)
	}

	order, err := sqlOrder(page.Sort, map[string]string{
		"id": "w.id", "name": "w.name", "description": "w.description",
		"currency": "w.currency", "balance": "w.balance",
		"initialvalue": "w.initial_value", "createdat": "w.created_at",
		"updatedat": "w.updated_at", "role": "wu.role",
		"defaultwallet": "wu.is_default", "membercount": "(SELECT count(*) FROM wallet_users sort_members WHERE sort_members.wallet_id = wu.wallet_id)",
	})
	if err != nil {
		return h.badRequest(path, err)
	}
	rows, err := h.db.Query(ctx, `
		SELECT w.id::text, w.name, w.description, w.currency::text,
		       w.balance::text, w.initial_value::text, w.created_at,
		       w.updated_at, wu.role::text, wu.is_default,
		       (SELECT count(*)::int FROM wallet_users members
		        WHERE members.wallet_id = wu.wallet_id)
	`+filterSQL+order+fmt.Sprintf(" LIMIT $6 OFFSET $7"), userID, query, pattern, role, scope, page.Size, page.Number*page.Size)
	if err != nil {
		return h.internalError(path, "query user wallets", err)
	}
	defer rows.Close()
	items := make([]walletResponse, 0)
	for rows.Next() {
		var item walletResponse
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Currency,
			&item.Balance, &item.InitialValue, &item.CreatedAt, &updatedAt,
			&item.Role, &item.Default, &item.MemberCount); err != nil {
			return h.internalError(path, "scan wallet", err)
		}
		if updatedAt.Valid {
			value := instantTime(updatedAt.Time)
			item.UpdatedAt = &value
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallets", err)
	}
	data := pageResult(items, total, len(items), page)
	return h.successLocalized(path, "wallet.list.retrieved", data, headers)
}

func (h *Handler) walletDetail(ctx context.Context, path, userID, walletID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	var item walletResponse
	var updatedAt pgtype.Timestamptz
	err := h.db.QueryRow(ctx, `
		SELECT w.id::text, w.name, w.description, w.currency::text,
		       w.balance::text, w.initial_value::text, w.created_at,
		       w.updated_at, wu.role::text, wu.is_default,
		       (SELECT count(*)::int FROM wallet_users members
		        WHERE members.wallet_id = w.id)
		FROM wallets w
		JOIN wallet_users wu ON wu.wallet_id = w.id
		WHERE w.id = $1::uuid AND wu.user_id = $2::uuid
	`, walletID, userID).Scan(&item.ID, &item.Name, &item.Description, &item.Currency,
		&item.Balance, &item.InitialValue, &item.CreatedAt, &updatedAt,
		&item.Role, &item.Default, &item.MemberCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return h.walletDenied(path, headers, false)
		}
		return h.internalError(path, "load authorized wallet", err)
	}
	if updatedAt.Valid {
		value := instantTime(updatedAt.Time)
		item.UpdatedAt = &value
	}
	return h.successLocalized(path, "wallet.retrieved", item, headers)
}

func (h *Handler) walletMembers(ctx context.Context, path, userID, walletID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	rows, err := h.db.Query(ctx, `
		SELECT u.id::text, u.email, u.name, u.picture_url,
		       wu.role::text, wu.created_at
		FROM wallet_users wu
		JOIN users u ON u.id = wu.user_id
		WHERE wu.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`, walletID, userID)
	if err != nil {
		return h.internalError(path, "query wallet members", err)
	}
	defer rows.Close()
	items := make([]walletMemberResponse, 0)
	for rows.Next() {
		var item walletMemberResponse
		var name, pictureURL pgtype.Text
		if err := rows.Scan(&item.ID, &item.Email, &name, &pictureURL, &item.Role, &item.JoinedAt); err != nil {
			return h.internalError(path, "scan wallet member", err)
		}
		if name.Valid {
			item.Name = &name.String
		}
		if pictureURL.Valid {
			item.PictureURL = &pictureURL.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallet members", err)
	}
	return h.successLocalized(path, "wallet.members.retrieved", items, headers)
}

func (h *Handler) walletExpenses(ctx context.Context, path, userID, walletID string, page pageRequest, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	var total int64
	if err := h.db.QueryRow(ctx, `
		SELECT count(*) FROM expenses e
		WHERE e.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`, walletID, userID).Scan(&total); err != nil {
		return h.internalError(path, "count wallet expenses", err)
	}
	order, err := sqlOrder(page.Sort, transactionEntitySortColumns("e"))
	if err != nil {
		return h.badRequest(path, err)
	}
	rows, err := h.db.Query(ctx, `
		SELECT e.id::text, e.title, e.description, e.amount::text,
		       e.date::text, e.recurring, e.wallet_id::text, w.name,
		       u.id::text, u.email, e.created_at
		FROM expenses e
		JOIN wallets w ON w.id = e.wallet_id
		JOIN users u ON u.id = e.user_id
		WHERE e.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`+order+fmt.Sprintf(" LIMIT $3 OFFSET $4"), walletID, userID, page.Size, page.Number*page.Size)
	if err != nil {
		return h.internalError(path, "query wallet expenses", err)
	}
	defer rows.Close()
	items := make([]expenseSummaryResponse, 0)
	for rows.Next() {
		var item expenseSummaryResponse
		var description pgtype.Text
		var recurring pgtype.Bool
		if err := rows.Scan(&item.ID, &item.Title, &description, &item.Amount,
			&item.Date, &recurring, &item.WalletID, &item.WalletName,
			&item.ContributorID, &item.ContributorName, &item.CreatedAt); err != nil {
			return h.internalError(path, "scan wallet expense", err)
		}
		if description.Valid {
			item.Description = &description.String
		}
		if recurring.Valid {
			item.Recurring = &recurring.Bool
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallet expenses", err)
	}
	return h.successLocalized(path, "wallet.expenses.retrieved", pageResult(items, total, len(items), page), headers)
}

func (h *Handler) walletIncomes(ctx context.Context, path, userID, walletID string, page pageRequest, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	var total int64
	if err := h.db.QueryRow(ctx, `
		SELECT count(*) FROM incomes i
		WHERE i.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`, walletID, userID).Scan(&total); err != nil {
		return h.internalError(path, "count wallet incomes", err)
	}
	order, err := sqlOrder(page.Sort, transactionEntitySortColumns("i"))
	if err != nil {
		return h.badRequest(path, err)
	}
	rows, err := h.db.Query(ctx, `
		SELECT i.id::text, i.title, i.description, i.amount::text,
		       i.date::text, i.wallet_id::text, w.name,
		       u.id::text, u.email, i.created_at, i.recurring
		FROM incomes i
		JOIN wallets w ON w.id = i.wallet_id
		JOIN users u ON u.id = i.user_id
		WHERE i.wallet_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $2::uuid
		  )
	`+order+fmt.Sprintf(" LIMIT $3 OFFSET $4"), walletID, userID, page.Size, page.Number*page.Size)
	if err != nil {
		return h.internalError(path, "query wallet incomes", err)
	}
	defer rows.Close()
	items := make([]incomeSummaryResponse, 0)
	for rows.Next() {
		var item incomeSummaryResponse
		var description pgtype.Text
		var recurring pgtype.Bool
		if err := rows.Scan(&item.ID, &item.Title, &description, &item.Amount,
			&item.Date, &item.WalletID, &item.WalletName,
			&item.ContributorID, &item.ContributorName, &item.CreatedAt, &recurring); err != nil {
			return h.internalError(path, "scan wallet income", err)
		}
		if description.Valid {
			item.Description = &description.String
		}
		if recurring.Valid {
			item.Recurring = &recurring.Bool
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate wallet incomes", err)
	}
	return h.successLocalized(path, "wallet.incomes.retrieved", pageResult(items, total, len(items), page), headers)
}

func (h *Handler) walletInfo(ctx context.Context, path, userID, walletID string, headers map[string]string) (events.APIGatewayV2HTTPResponse, error) {
	location, err := time.LoadLocation("America/El_Salvador")
	if err != nil {
		return h.internalError(path, "load business timezone", err)
	}
	today := time.Now().In(location)
	firstDay := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, location)
	lastDay := firstDay.AddDate(0, 1, -1)

	var item walletInfoResponse
	var lastActivity pgtype.Timestamptz
	var highestExpense pgtype.Text
	var highestExpenseAmount pgtype.Numeric
	if err := h.db.QueryRow(ctx, `
		SELECT
			(SELECT max(activity.created_at) FROM (
				SELECT created_at FROM expenses WHERE wallet_id = $1::uuid
				UNION ALL
				SELECT created_at FROM incomes WHERE wallet_id = $1::uuid
				UNION ALL
				SELECT created_at FROM transfer
				WHERE from_wallet_id = $1::uuid OR to_wallet_id = $1::uuid
			) activity),
			(SELECT title FROM expenses WHERE wallet_id = $1::uuid
			 ORDER BY amount DESC LIMIT 1),
			(SELECT amount FROM expenses WHERE wallet_id = $1::uuid
			 ORDER BY amount DESC LIMIT 1),
			(SELECT coalesce(sum(amount), 0)::text FROM expenses
			 WHERE wallet_id = $1::uuid AND date BETWEEN $2 AND $3),
			(SELECT (
				(SELECT count(*) FROM expenses WHERE wallet_id = $1::uuid) +
				(SELECT count(*) FROM incomes WHERE wallet_id = $1::uuid) +
				(SELECT count(*) FROM transfer
				 WHERE from_wallet_id = $1::uuid OR to_wallet_id = $1::uuid)
			)::bigint),
			(SELECT initial_value::text FROM wallets WHERE id = $1::uuid)
		WHERE EXISTS (
		    SELECT 1 FROM wallet_users access
		    WHERE access.wallet_id = $1::uuid AND access.user_id = $4::uuid
		)
	`, walletID, firstDay.Format("2006-01-02"), lastDay.Format("2006-01-02"), userID).Scan(
		&lastActivity, &highestExpense, &highestExpenseAmount,
		&item.ExpensesThisMonth, &item.Transactions, &item.InitialValue,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return h.walletDenied(path, headers, false)
		}
		return h.internalError(path, "query wallet information", err)
	}
	if lastActivity.Valid {
		value := instantTime(lastActivity.Time)
		item.LastActivity = &value
	}
	if highestExpense.Valid {
		item.HighestExpense = &highestExpense.String
	}
	if highestExpenseAmount.Valid {
		amount, err := highestExpenseAmount.Value()
		if err != nil {
			return h.internalError(path, "decode highest wallet expense amount", err)
		}
		text, err := numericText(amount)
		if err != nil {
			return h.internalError(path, "format highest wallet expense amount", err)
		}
		decimal := decimalNumber(text)
		item.HighestExpenseAmount = &decimal
	}

	rows, err := h.db.Query(ctx, `
		SELECT title, amount::text, type::text, next_execution_date::text
		FROM recurring_transactions
		WHERE wallet_id = $1::uuid AND active = true
		  AND next_execution_date >= $2::date
		  AND EXISTS (
		      SELECT 1 FROM wallet_users access
		      WHERE access.wallet_id = $1::uuid AND access.user_id = $3::uuid
		  )
		ORDER BY next_execution_date ASC
		LIMIT 3
	`, walletID, today.Format("2006-01-02"), userID)
	if err != nil {
		return h.internalError(path, "query upcoming wallet transactions", err)
	}
	defer rows.Close()
	item.Upcoming = make([]upcomingTransactionItem, 0)
	for rows.Next() {
		var upcoming upcomingTransactionItem
		if err := rows.Scan(&upcoming.Title, &upcoming.Amount, &upcoming.Type, &upcoming.NextExecutionDate); err != nil {
			return h.internalError(path, "scan upcoming wallet transaction", err)
		}
		item.Upcoming = append(item.Upcoming, upcoming)
	}
	if err := rows.Err(); err != nil {
		return h.internalError(path, "iterate upcoming wallet transactions", err)
	}
	return h.successLocalized(path, "wallet.info.retrieved", item, headers)
}

func transactionEntitySortColumns(alias string) map[string]string {
	return map[string]string{
		"id": alias + ".id", "title": alias + ".title",
		"description": alias + ".description", "amount": alias + ".amount",
		"date": alias + ".date", "source": alias + ".source",
		"createdat": alias + ".created_at", "editcount": alias + ".edit_count",
		"categorizationchanges": alias + ".categorization_changes",
		"confidencescore":       alias + ".confidence_score",
		"recurring":             alias + ".recurring",
		"recurrencepattern":     alias + ".recurrence_pattern",
	}
}

func sqlOrder(orders []sortOrder, columns map[string]string) (string, error) {
	if len(orders) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(orders))
	for _, order := range orders {
		column, ok := columns[strings.ToLower(order.Property)]
		if !ok {
			return "", fmt.Errorf("unsupported sort property %q", order.Property)
		}
		direction := "DESC"
		if order.Ascending {
			direction = "ASC"
		}
		parts = append(parts, column+" "+direction)
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}

func numericText(value any) (string, error) {
	switch number := value.(type) {
	case string:
		return number, nil
	case []byte:
		return string(number), nil
	default:
		return "", fmt.Errorf("unexpected pgx numeric value type %T", value)
	}
}
