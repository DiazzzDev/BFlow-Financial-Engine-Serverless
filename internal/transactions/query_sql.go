package transactions

import (
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

const transactionCommonCTE = `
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

const transactionExpenseBranch = `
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
	  AND ($6::boolean = false OR upper(e.title) LIKE $5
	       OR upper(e.description) LIKE $5)
	  AND ($8::boolean = false OR e.user_id = ANY(string_to_array($7, ',')::uuid[]))
	  AND ($9::date IS NULL OR e.date >= $9::date)
	  AND ($10::date IS NULL OR e.date <= $10::date)
	  AND ($3::uuid IS NULL OR e.wallet_id = $3::uuid)
	  AND ($13::boolean = false OR e.category_id = ANY(string_to_array($14, ',')::uuid[]))
	  AND ($15::numeric IS NULL OR e.amount >= $15::numeric)
	  AND ($16::numeric IS NULL OR e.amount <= $16::numeric)
`

const transactionIncomeBranch = `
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
	  AND ($6::boolean = false OR upper(i.title) LIKE $5
	       OR upper(i.description) LIKE $5)
	  AND ($8::boolean = false OR i.user_id = ANY(string_to_array($7, ',')::uuid[]))
	  AND ($9::date IS NULL OR i.date >= $9::date)
	  AND ($10::date IS NULL OR i.date <= $10::date)
	  AND ($3::uuid IS NULL OR i.wallet_id = $3::uuid)
	  AND ($13::boolean = false OR i.category_id = ANY(string_to_array($14, ',')::uuid[]))
	  AND ($15::numeric IS NULL OR i.amount >= $15::numeric)
	  AND ($16::numeric IS NULL OR i.amount <= $16::numeric)
`

const transactionTransferBranch = `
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

type builtQuery struct {
	countSQL  string
	pageSQL   string
	countArgs []any
	pageArgs  []any
}

func buildQuery(request ListRequest) builtQuery {
	branches := []string{transactionExpenseBranch, transactionIncomeBranch, transactionTransferBranch}
	if request.Filters.Type != nil {
		switch *request.Filters.Type {
		case "EXPENSE":
			branches = branches[:1]
		case "INCOME":
			branches = branches[1:2]
		case "TRANSFER":
			branches = branches[2:]
		}
	}
	unified := strings.Join(branches, "\nUNION ALL\n")
	sortColumn, sortDirection := transactionSort(request.Page.Sort)
	countSQL := transactionCommonCTE + " SELECT count(*) FROM (" + unified + ") unified_rows"
	pageSQL := transactionCommonCTE + " SELECT * FROM (" + unified + ") unified_rows ORDER BY " +
		sortColumn + " " + sortDirection + " LIMIT $17 OFFSET $18"

	var scopeWalletID *string
	if !request.Global {
		scopeWalletID = &request.WalletID
	}
	filters := request.Filters
	args := []any{
		request.UserID, scopeWalletID, filters.FilterWalletID, filters.Type,
		filters.QueryPattern, filters.QueryPattern != nil, filters.ContributorIDs,
		filters.HasContributors, filters.DateFrom, filters.DateTo,
		filters.DateFromInstant, filters.DateToExclusive, filters.HasCategories,
		filters.CategoryIDs, filters.MinimumAmount, filters.MaximumAmount,
	}
	pageArgs := append(append([]any(nil), args...), request.Page.Size, request.Page.Number*request.Page.Size)
	return builtQuery{countSQL: countSQL, pageSQL: pageSQL, countArgs: args, pageArgs: pageArgs}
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
