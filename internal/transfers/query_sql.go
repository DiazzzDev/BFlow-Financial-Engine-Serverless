package transfers

import "github.com/diazzzdev/bflow-serverless/internal/platform/paging"

const transferSelectSQL = `SELECT t.id::text,t.from_wallet_id::text,from_wallet.name,
t.to_wallet_id::text,to_wallet.name,t.amount::text,t.description,t.status::text
FROM transfer t JOIN wallets from_wallet ON from_wallet.id=t.from_wallet_id
JOIN wallets to_wallet ON to_wallet.id=t.to_wallet_id`

const transferByIDSQL = transferSelectSQL + " WHERE t.id=$1::uuid AND t.user_id=$2::uuid"

const countTransfersSQL = `SELECT count(*) FROM transfer t WHERE t.user_id=$1::uuid`

const countWalletTransfersSQL = `SELECT count(*) FROM transfer t WHERE t.user_id=$1::uuid
AND (t.from_wallet_id=$2::uuid OR t.to_wallet_id=$2::uuid)`

var transferSortColumns = map[string]string{
	"id": "t.id", "fromwallet": "t.from_wallet_id", "towallet": "t.to_wallet_id",
	"amount": "t.amount", "description": "t.description", "status": "t.status",
	"createdat": "t.created_at", "user": "t.user_id",
}

type transferPageQueryParts struct {
	countSQL  string
	pageSQL   string
	countArgs []any
	pageArgs  []any
}

func transferPageQuery(userID, walletID, order string, page paging.Request) transferPageQueryParts {
	query := transferPageQueryParts{}
	if walletID == "" {
		query.countSQL = countTransfersSQL
		query.countArgs = []any{userID}
		query.pageSQL = transferSelectSQL + " WHERE t.user_id=$1::uuid" + order + " LIMIT $2 OFFSET $3"
		query.pageArgs = []any{userID, page.Size, page.Number * page.Size}
	} else {
		query.countSQL = countWalletTransfersSQL
		query.countArgs = []any{userID, walletID}
		query.pageSQL = transferSelectSQL + ` WHERE t.user_id=$1::uuid
AND (t.from_wallet_id=$2::uuid OR t.to_wallet_id=$2::uuid)` + order + " LIMIT $3 OFFSET $4"
		query.pageArgs = []any{userID, walletID, page.Size, page.Number * page.Size}
	}
	return query
}
