package recurring

const dueIDsSQL = `
	SELECT id::text, COUNT(*) OVER() AS due_count FROM recurring_transactions
	WHERE active=true AND next_execution_date <= $1::date
	AND (end_date IS NULL OR end_date >= $1::date)
	ORDER BY next_execution_date, id
	LIMIT $2`

const lockDueSQL = `
	SELECT r.id::text,r.user_id::text,u.status,LOWER(COALESCE(u.language,'es')),
		r.type,r.title,r.description,r.amount::text,r.wallet_id::text,
		COALESCE(r.category_id::text,''),r.frequency,r.interval_value,
		r.next_execution_date,r.end_date
	FROM recurring_transactions r JOIN users u ON u.id=r.user_id
	WHERE r.id=$1::uuid AND r.active=true AND r.next_execution_date <= $2::date
	AND (r.end_date IS NULL OR r.end_date >= $2::date)
	FOR UPDATE OF r`

const advanceSQL = `
	UPDATE recurring_transactions SET next_execution_date=$2::date,active=$3,
	failed_attempts=0,last_failure_reason=NULL WHERE id=$1::uuid`

const recordFailureSQL = `
	UPDATE recurring_transactions
	SET failed_attempts=failed_attempts+1,last_failure_reason=$2,
	last_failure_at=$3,active=CASE WHEN failed_attempts+1 >= 3 THEN false ELSE active END
	WHERE id=$1::uuid
	RETURNING user_id::text,title,amount::text,failed_attempts,NOT active,last_failure_reason`

const failureRecipientSQL = `SELECT email,COALESCE(name,''),COALESCE(language,'es') FROM users WHERE id=$1::uuid`
