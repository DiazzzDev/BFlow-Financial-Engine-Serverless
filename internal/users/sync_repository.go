package users

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

const createUserSQL = `INSERT INTO users(id,cognito_sub,email,name,name_source,picture_url,picture_source,language,email_verified,status,created_at,updated_at)
	VALUES(gen_random_uuid(),$1,$2,NULLIF($3,''),'GOOGLE',NULLIF($4,''),$5,'ES',$6,'ACTIVE',now(),now()) RETURNING id::text`

const updateCognitoUserSQL = `UPDATE users SET cognito_sub=$2,email_verified=email_verified OR $3,
	name=CASE WHEN name_source <> 'USER' AND NULLIF($4,'') IS NOT NULL THEN $4 ELSE name END,
	picture_url=CASE WHEN picture_source <> 'S3' AND NULLIF($5,'') IS NOT NULL THEN $5 ELSE picture_url END,
	picture_source=CASE WHEN picture_source <> 'S3' AND NULLIF($5,'') IS NOT NULL THEN 'GOOGLE' ELSE picture_source END,
	updated_at=now() WHERE id=$1::uuid`

func createUser(ctx context.Context, tx pgx.Tx, identity Identity) (string, error) {
	pictureSource := "NONE"
	if identity.Picture != "" {
		pictureSource = "GOOGLE"
	}
	var id string
	err := tx.QueryRow(ctx, createUserSQL, identity.Subject,
		strings.ToLower(strings.TrimSpace(identity.Email)), identity.Name,
		identity.Picture, pictureSource, identity.EmailVerified).Scan(&id)
	return id, err
}

func updateCognitoUser(ctx context.Context, tx pgx.Tx, id string, identity Identity) error {
	_, err := tx.Exec(ctx, updateCognitoUserSQL, id, identity.Subject,
		identity.EmailVerified, identity.Name, identity.Picture)
	return err
}

func bootstrapUser(ctx context.Context, tx pgx.Tx, userID string) error {
	if err := ensureDefaultWallet(ctx, tx, userID); err != nil {
		return err
	}
	if err := ensureFreeSubscription(ctx, tx, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, addDefaultRoleSQL, userID)
	return err
}

func ensureDefaultWallet(ctx context.Context, tx pgx.Tx, userID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, walletMembershipExistsSQL, userID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	var walletID string
	if err := tx.QueryRow(ctx, createDefaultWalletSQL).Scan(&walletID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, addDefaultWalletMemberSQL, walletID, userID)
	return err
}

func ensureFreeSubscription(ctx context.Context, tx pgx.Tx, userID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, activeSubscriptionExistsSQL, userID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	var subscriptionID string
	return tx.QueryRow(ctx, createFreeSubscriptionSQL, userID).Scan(&subscriptionID)
}

const addDefaultRoleSQL = `INSERT INTO user_roles(user_id,role) VALUES($1::uuid,'ROLE_USER') ON CONFLICT DO NOTHING`
const walletMembershipExistsSQL = `SELECT EXISTS(SELECT 1 FROM wallet_users WHERE user_id=$1::uuid)`
const createDefaultWalletSQL = `INSERT INTO wallets(id,name,description,currency,balance,initial_value,created_at,updated_at,version)
	VALUES(gen_random_uuid(),'Personal','Default wallet','USD',0,0,now(),now(),0) RETURNING id::text`
const addDefaultWalletMemberSQL = `INSERT INTO wallet_users(id,wallet_id,user_id,role,created_at,is_default)
	VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'OWNER',now(),true)`
const activeSubscriptionExistsSQL = `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1::uuid AND status='ACTIVE')`
const createFreeSubscriptionSQL = `INSERT INTO subscriptions(id,user_id,plan_id,status,billing_amount,starts_at,auto_renew,provider,created_at,updated_at)
	SELECT gen_random_uuid(),$1::uuid,p.id,'ACTIVE',p.price,now(),false,'wompi',now(),now() FROM plans p WHERE p.code='FREE' RETURNING id::text`
