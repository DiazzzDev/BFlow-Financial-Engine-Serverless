package maintenance

const accountDeletionGhostID = "00000000-0000-0000-0000-000000000001"

const dueAccountDeletionsSQL = `SELECT id::text FROM users
WHERE status='PENDING_DELETION' AND deletion_requested_at < $1
ORDER BY deletion_requested_at,id`

const accountDeletionUserSQL = `SELECT email,COALESCE(cognito_sub,'') FROM users
WHERE id=$1::uuid AND status='PENDING_DELETION' AND deletion_requested_at < $2 FOR UPDATE`

const accountDeletionWalletsSQL = `SELECT wu.wallet_id::text,count(*) FROM wallet_users wu
WHERE wu.wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id=$1::uuid)
GROUP BY wu.wallet_id ORDER BY wu.wallet_id`

const accountDeletionReceiptKeysSQL = `SELECT DISTINCT sf.object_key FROM stored_files sf
WHERE sf.user_id=$1::uuid AND (
 EXISTS (SELECT 1 FROM expenses e WHERE e.receipt_file_id=sf.id AND e.wallet_id=ANY($2::uuid[]))
 OR EXISTS (SELECT 1 FROM incomes i WHERE i.receipt_file_id=sf.id AND i.wallet_id=ANY($2::uuid[]))
) ORDER BY sf.object_key`

const deletePersonalTransfersSQL = `DELETE FROM transfer WHERE from_wallet_id=ANY($1::uuid[]) OR to_wallet_id=ANY($1::uuid[])`
const deletePersonalExpensesSQL = `DELETE FROM expenses WHERE wallet_id=ANY($1::uuid[])`
const deletePersonalIncomesSQL = `DELETE FROM incomes WHERE wallet_id=ANY($1::uuid[])`
const deletePersonalReceiptUploadsSQL = `DELETE FROM receipt_uploads WHERE wallet_id=ANY($1::uuid[])`
const deletePersonalStoredFilesSQL = `DELETE FROM stored_files WHERE object_key=ANY($1::text[])`
const reassignAccountExpensesSQL = `UPDATE expenses SET user_id=$2::uuid WHERE user_id=$1::uuid`
const reassignAccountIncomesSQL = `UPDATE incomes SET user_id=$2::uuid WHERE user_id=$1::uuid`
const reassignAccountTransfersSQL = `UPDATE transfer SET user_id=$2::uuid WHERE user_id=$1::uuid`
const reassignAccountReceiptUploadsSQL = `UPDATE receipt_uploads SET user_id=$2::uuid WHERE user_id=$1::uuid`
const reassignAccountStoredFilesSQL = `UPDATE stored_files SET user_id=$2::uuid WHERE user_id=$1::uuid
AND id IN (SELECT receipt_file_id FROM expenses WHERE receipt_file_id IS NOT NULL)`
const reassignAccountSubscriptionsSQL = `UPDATE subscriptions SET user_id=$2::uuid,billing_email=$3 WHERE user_id=$1::uuid`
const reassignAccountPaymentsSQL = `UPDATE payments SET user_id=$2::uuid,billing_email=$3 WHERE user_id=$1::uuid`
