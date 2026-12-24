package transfers

const resolveUserSQL = `SELECT id::text,status FROM users WHERE cognito_sub=$1`
const walletMembershipSQL = `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid)`
const lockWalletSQL = `SELECT id::text,name,currency,balance::text FROM wallets WHERE id=$1::uuid FOR UPDATE`
const changeBalanceSQL = `UPDATE wallets SET balance=balance+$2::numeric,version=version+1,updated_at=now() WHERE id=$1::uuid`
const insertTransferSQL = `
	INSERT INTO transfer(id,from_wallet_id,to_wallet_id,amount,description,status,user_id,created_at)
	VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3::numeric,$4,'COMPLETED',$5::uuid,now())
	RETURNING id::text`
