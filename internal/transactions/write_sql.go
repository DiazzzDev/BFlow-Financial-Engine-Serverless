package transactions

const resolveWriteUserSQL = `SELECT id::text, status FROM users WHERE cognito_sub=$1`

const transactionAuditSQL = `
	INSERT INTO audit_records(id,user_id,actor_type,source,http_method,path,
	 resource_type,http_status,result,created_at)
	VALUES(gen_random_uuid(),$1::uuid,'USER','WEB',$2,$3,$4,$5,$6,now())`

const membershipSQL = `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid)`
const categorySQL = `SELECT id::text,name,type,icon,color FROM categories WHERE id=$1::uuid`
const walletLockSQL = `SELECT id::text FROM wallets WHERE id=$1::uuid FOR UPDATE`
const adjustWalletBalanceSQL = `UPDATE wallets SET balance=balance+$2::numeric,version=version+1,updated_at=now() WHERE id=$1::uuid`
const insertRecurringSQL = `
	INSERT INTO recurring_transactions(id,type,title,description,amount,frequency,interval_value,
	 next_execution_date,start_date,active,wallet_id,category_id,user_id,failed_attempts)
	VALUES(gen_random_uuid(),$1,$2,$3,$4::numeric,$5,1,$6::date,$7::date,true,$8::uuid,$9::uuid,$10::uuid,0)
	RETURNING id::text`
const recurringPlanSQL = `
	SELECT pf.enabled,pf."limit",f.name FROM subscriptions s
	JOIN plans p ON p.id=s.plan_id JOIN plan_features pf ON pf.plan_id=p.id
	JOIN features f ON f.id=pf.feature_id
	WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE') AND f.code='RECURRING_TRANSACTIONS'
	ORDER BY CASE WHEN s.status='ACTIVE' THEN 0 ELSE 1 END LIMIT 1`
const activeRecurringCountSQL = `SELECT count(*) FROM recurring_transactions WHERE user_id=$1::uuid AND active=true`
const deactivateRecurringSQL = `UPDATE recurring_transactions SET active=false WHERE id=$1::uuid AND user_id=$2::uuid`
const recurringFrequencySQL = `SELECT frequency FROM recurring_transactions WHERE id=$1::uuid AND user_id=$2::uuid`
const updateRecurringSQL = `
	UPDATE recurring_transactions SET title=$3,description=$4,amount=$5::numeric,wallet_id=$6::uuid,
	 category_id=$7::uuid,frequency=$8,next_execution_date=COALESCE(NULLIF($9,'')::date,next_execution_date)
	 WHERE id=$1::uuid AND user_id=$2::uuid`
const affectedBudgetsSQL = `
	SELECT b.id::text,b.user_id::text,COALESCE(b.wallet_id::text,''),b.period::text,b.amount::text,
	 b.start_date::text,b.scope::text,COALESCE(b.category_id::text,''),COALESCE(b.last_alert_status,'OK'),b.currency,
	 b.threshold_warning,b.threshold_critical FROM budgets b
	 WHERE b.wallet_id=$1::uuid OR (b.scope='CATEGORY_GLOBAL' AND b.category_id=$2::uuid
	 AND b.user_id IN (SELECT user_id FROM wallet_users WHERE wallet_id=$1::uuid))`
const budgetSpendSQL = `
	SELECT COALESCE(sum(e.amount),0)::text FROM expenses e
	WHERE e.date BETWEEN $1::date AND $2::date AND
	 ((NULLIF($3,'') IS NOT NULL AND e.wallet_id=NULLIF($3,'')::uuid) OR ($3::text='' AND e.wallet_id IN
	  (SELECT wu.wallet_id FROM wallet_users wu JOIN wallets w ON w.id=wu.wallet_id
	   WHERE wu.user_id=$4::uuid AND w.currency=$5))) AND
	 ($6::text='' OR e.category_id=NULLIF($6,'')::uuid)`
const resetBudgetPeriodSQL = `UPDATE budgets SET start_date=$2::date,last_alert_status='OK',updated_at=now() WHERE id=$1::uuid`
const updateBudgetAlertStatusSQL = `UPDATE budgets SET last_alert_status=$2,updated_at=now() WHERE id=$1::uuid`
const insertBudgetNotificationSQL = `
	INSERT INTO notifications(id,user_id,type,title,message,"read",created_at)
	VALUES(gen_random_uuid(),$1::uuid,$2,$3,$4,false,now())
	RETURNING id::text,user_id::text,type,title,message`
const walletBudgetMembersSQL = `SELECT w.name,count(wu.user_id) FROM wallets w
	LEFT JOIN wallet_users wu ON wu.wallet_id=w.id WHERE w.id=$1::uuid GROUP BY w.name`
const insertGroupBudgetNotificationsSQL = `
	INSERT INTO notifications(id,user_id,type,title,message,"read",created_at)
	SELECT gen_random_uuid(),wu.user_id,'BUDGET_GROUP_SUCCESS','Team budget completed!',
	 w.name || ' stayed within budget this period',false,now()
	FROM wallet_users wu JOIN wallets w ON w.id=wu.wallet_id WHERE wu.wallet_id=$1::uuid
	RETURNING id::text,user_id::text,type,title,message`
const notificationRecipientSQL = `SELECT email,COALESCE(name,''),COALESCE(language,'ES') FROM users WHERE id=$1::uuid`
const enabledNotificationTokensSQL = `SELECT id::text,token FROM notification_device_tokens WHERE user_id=$1::uuid AND enabled=true`
const disableNotificationTokenSQL = `UPDATE notification_device_tokens SET enabled=false,updated_at=now() WHERE id=$1::uuid`

func loadTransactionSQL(table string) string {
	return `SELECT id::text,wallet_id::text,amount::text,category_id::text,
	 recurring,recurrence_pattern,recurring_transaction_id::text FROM ` + table +
		` WHERE id=$1::uuid`
}

const insertIncomeSQL = `
	INSERT INTO incomes(id,title,description,amount,date,wallet_id,category_id,user_id,
	 source,created_at,edit_count,categorization_changes,auto_generated,recurring,
	 recurrence_pattern,recurring_transaction_id,receipt_file_id)
	VALUES(gen_random_uuid(),$1,$2,$3::numeric,$4::date,$5::uuid,$6::uuid,$7::uuid,
	 $8,now(),0,0,$9,$10,$11,$12::uuid,NULL) RETURNING id::text`

const insertExpenseSQL = `
	INSERT INTO expenses(id,title,description,amount,date,wallet_id,category_id,user_id,
	 source,created_at,edit_count,categorization_changes,auto_generated,recurring,
	 recurrence_pattern,recurring_transaction_id,receipt_file_id,is_default)
	VALUES(gen_random_uuid(),$1,$2,$3::numeric,$4::date,$5::uuid,$6::uuid,$7::uuid,
	 $8,now(),0,0,$9,$10,$11,$12::uuid,NULL,false) RETURNING id::text`

const defaultOwnedWalletSQL = `
	SELECT wallet_id::text FROM wallet_users
	WHERE user_id=$1::uuid AND role='OWNER'
	ORDER BY is_default DESC,created_at ASC LIMIT 1`

const insertQuickIncomeSQL = `
	INSERT INTO incomes(id,title,amount,date,wallet_id,user_id,source,created_at,
	 edit_count,categorization_changes,auto_generated,recurring)
	VALUES(gen_random_uuid(),'Quick income',$1::numeric,$2::date,$3::uuid,$4::uuid,
	 'quick',now(),0,0,true,false) RETURNING id::text`

const insertQuickExpenseSQL = `
	INSERT INTO expenses(id,title,amount,date,wallet_id,user_id,source,created_at,
	 edit_count,categorization_changes,auto_generated,confidence_score,recurring,is_default)
	VALUES(gen_random_uuid(),'Quick expense',$1::numeric,$2::date,$3::uuid,$4::uuid,
	 'quick',now(),0,0,true,0.0,false,false) RETURNING id::text`

func updateTransactionSQL(table string) string {
	return `UPDATE ` + table + ` SET title=$2,description=$3,amount=$4::numeric,date=$5::date,
	 wallet_id=$6::uuid,category_id=$7::uuid,recurring=$8,recurrence_pattern=$9,
	 recurring_transaction_id=$10::uuid WHERE id=$1::uuid`
}

func deleteTransactionSQL(table string) string {
	return `DELETE FROM ` + table + ` WHERE id=$1::uuid`
}

func loadWriteResponseSQL(table string) string {
	return `SELECT t.id::text,t.title,t.description,t.amount::text,t.date::text,
	 c.id::text,c.name,c.type,c.icon,c.color,t.recurring,w.id::text,w.name,
	 u.id::text,u.email,t.source,t.created_at,t.edit_count,t.categorization_changes,
	 t.confidence_score,t.recurrence_pattern,t.recurring_transaction_id::text,t.receipt_file_id::text
	 FROM ` + table + ` t JOIN wallets w ON w.id=t.wallet_id JOIN users u ON u.id=t.user_id
	 LEFT JOIN categories c ON c.id=t.category_id WHERE t.id=$1::uuid`
}
