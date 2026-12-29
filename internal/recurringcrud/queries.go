package recurringcrud

const resolveUserSQL = `SELECT id::text FROM users WHERE cognito_sub=$1`
const activeUserStatusSQL = `SELECT status FROM users WHERE id=$1::uuid`
const walletMembershipSQL = `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid)`
const defaultWalletSQL = `
	SELECT wallet_id::text FROM wallet_users
	WHERE user_id=$1::uuid AND role='OWNER'
	ORDER BY is_default DESC,created_at ASC LIMIT 1`
const explicitWalletSQL = `SELECT wallet_id::text FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid`
const categoryTypeSQL = `SELECT type::text FROM categories WHERE id=$1::uuid`
const currentSubscriptionSQL = `
	SELECT s.plan_id::text,p.code FROM subscriptions s JOIN plans p ON p.id=s.plan_id
	WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE')
	ORDER BY CASE WHEN s.status='ACTIVE' THEN 0 ELSE 1 END LIMIT 1`
const recurringFeatureSQL = `
	SELECT pf.enabled,pf."limit",f.name FROM plan_features pf JOIN features f ON f.id=pf.feature_id
	WHERE pf.plan_id=$1::uuid AND f.code='RECURRING_TRANSACTIONS'`
const activeRecurringCountSQL = `SELECT count(*) FROM recurring_transactions WHERE user_id=$1::uuid AND active=true`
const insertRecurringSQL = `
	INSERT INTO recurring_transactions(id,type,title,description,amount,frequency,interval_value,
	 next_execution_date,start_date,end_date,active,wallet_id,category_id,user_id,failed_attempts)
	VALUES(gen_random_uuid(),$1,$2,$3,$4::numeric,$5,$6,$7::date,$8::date,$9::date,$10,
	 $11::uuid,$12::uuid,$13::uuid,0) RETURNING id::text`
const recurringSelectColumns = `
	r.id::text,r.title,r.amount::text,r.type::text,r.frequency::text,r.interval_value,
	r.start_date::text,r.end_date::text,r.next_execution_date::text,r.active,
	r.wallet_id::text,r.category_id::text,r.user_id::text`
const listUserSQL = `SELECT ` + recurringSelectColumns + ` FROM recurring_transactions r WHERE r.user_id=$1::uuid`
const listWalletSQL = `SELECT ` + recurringSelectColumns + ` FROM recurring_transactions r WHERE r.wallet_id=$1::uuid ORDER BY r.next_execution_date ASC`
const recurringByIDSQL = `SELECT ` + recurringSelectColumns + ` FROM recurring_transactions r WHERE r.id=$1::uuid`
const recurringResponseByIDSQL = recurringByIDSQL
const updateRecurringSQL = `
	UPDATE recurring_transactions SET title=$3,description=$4,amount=$5::numeric,
	 wallet_id=$6::uuid,category_id=$7::uuid,type=$8,frequency=$9,interval_value=$10,
	 start_date=$11::date,end_date=$12::date,
	 next_execution_date=CASE WHEN $13::boolean THEN $14::date ELSE next_execution_date END,
	 active=CASE WHEN $12::date IS NOT NULL AND
	  (CASE WHEN $13::boolean THEN $14::date ELSE next_execution_date END)>$12::date
	  THEN false ELSE active END
	WHERE id=$1::uuid AND user_id=$2::uuid`
const toggleRecurringSQL = `UPDATE recurring_transactions SET active=$2 WHERE id=$1::uuid`
const updateRecurringEndDateSQL = `UPDATE recurring_transactions SET end_date=$2::date WHERE id=$1::uuid`
const deleteRecurringSQL = `DELETE FROM recurring_transactions WHERE id=$1::uuid`
