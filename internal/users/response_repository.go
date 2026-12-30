package users

import (
	"context"
	"errors"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/jackc/pgx/v5"
)

const userWalletsSQL = `SELECT w.id::text,w.name,w.description,w.currency::text,w.balance::text,w.initial_value::text,
	w.created_at,w.updated_at,wu.role::text,wu.is_default,
	(SELECT count(*)::int FROM wallet_users m WHERE m.wallet_id=w.id)
	FROM wallet_users wu JOIN wallets w ON w.id=wu.wallet_id WHERE wu.user_id=$1::uuid`

const currentSubscriptionSQL = `SELECT s.id::text,p.name,s.status,p.billing_period,s.provider,s.billing_amount::text,
	s.starts_at,s.ends_at,s.next_billing_at,s.trial_ends_at,s.current_period_end,s.cancel_at_period_end
	FROM subscriptions s JOIN plans p ON p.id=s.plan_id
	WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE')
	ORDER BY (s.status='ACTIVE') DESC,s.created_at DESC LIMIT 1`

const currentPlanSQL = `SELECT p.code,p.name,s.status,p.price::text,p.billing_period,
	s.trial_ends_at,s.current_period_end,s.cancel_at_period_end FROM subscriptions s
	JOIN plans p ON p.id=s.plan_id WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE')
	ORDER BY (s.status='ACTIVE') DESC,s.created_at DESC LIMIT 1`

const currentPlanFeaturesSQL = `SELECT f.code,pf.enabled,pf."limit" FROM subscriptions s
	JOIN plan_features pf ON pf.plan_id=s.plan_id JOIN features f ON f.id=pf.feature_id
	WHERE s.id=(SELECT s2.id FROM subscriptions s2 WHERE s2.user_id=$1::uuid
	AND s2.status IN ('ACTIVE','PAST_DUE') ORDER BY (s2.status='ACTIVE') DESC,s2.created_at DESC LIMIT 1)`

// SyncResponse performs the corresponding operation for this package.
func (repository *PostgresRepository) SyncResponse(ctx context.Context, userID string, isNew bool) (any, error) {
	user, err := repository.ProfileByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	wallets, err := repository.wallets(ctx, userID)
	if err != nil {
		return nil, err
	}
	subscription, err := repository.subscription(ctx, userID)
	if err != nil {
		return nil, err
	}
	plan, err := repository.currentPlan(ctx, userID)
	if err != nil {
		return nil, err
	}
	return SyncResponse{ID: user.ID, Email: user.Email, Roles: user.Roles, IsNewUser: isNew,
		Subscription: subscription, Plan: plan, Wallets: wallets, Profile: user,
		AccountPendingDeletion: user.Status == "PENDING_DELETION"}, nil
}

// ProfileByID performs the corresponding operation for this package.
func (repository *PostgresRepository) ProfileByID(ctx context.Context, id string) (Profile, error) {
	var result Profile
	var name, pictureURL *string
	err := repository.db.QueryRow(ctx,
		`SELECT id::text,email,name,picture_url,status,language FROM users WHERE id=$1::uuid`, id).
		Scan(&result.ID, &result.Email, &name, &pictureURL, &result.Status, &result.Language)
	if err != nil {
		return Profile{}, err
	}
	result.Name, result.PictureURL = name, pictureURL
	result.Roles, err = repository.userRoles(ctx, id)
	return result, err
}

func (repository *PostgresRepository) wallets(ctx context.Context, userID string) ([]Wallet, error) {
	rows, err := repository.db.Query(ctx, userWalletsSQL, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	wallets := make([]Wallet, 0)
	for rows.Next() {
		wallet, err := scanWallet(rows)
		if err != nil {
			return nil, err
		}
		wallets = append(wallets, wallet)
	}
	return wallets, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scanWallet(row rowScanner) (Wallet, error) {
	var wallet Wallet
	var balance, initialValue string
	err := row.Scan(&wallet.ID, &wallet.Name, &wallet.Description, &wallet.Currency,
		&balance, &initialValue, &wallet.CreatedAt, &wallet.UpdatedAt,
		&wallet.Role, &wallet.Default, &wallet.MemberCount)
	if err == nil {
		wallet.Balance, wallet.InitialValue = json.Number(balance), json.Number(initialValue)
	}
	return wallet, err
}

func (repository *PostgresRepository) subscription(ctx context.Context, userID string) (*Subscription, error) {
	var result Subscription
	var amount string
	err := repository.db.QueryRow(ctx, currentSubscriptionSQL, userID).Scan(&result.ID,
		&result.PlanName, &result.Status, &result.BillingPeriod, &result.Provider,
		&amount, &result.StartsAt, &result.EndsAt, &result.NextBillingAt, &result.TrialEndsAt,
		&result.CurrentPeriodEnd, &result.CancelAtPeriodEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err == nil {
		result.BillingAmount = json.Number(amount)
	}
	return &result, err
}

func (repository *PostgresRepository) currentPlan(ctx context.Context, userID string) (*Plan, error) {
	var result Plan
	var amount string
	err := repository.db.QueryRow(ctx, currentPlanSQL, userID).Scan(&result.PlanCode,
		&result.PlanName, &result.Status, &amount, &result.BillingPeriod, &result.TrialEndsAt,
		&result.CurrentPeriodEnd, &result.CancelAtPeriodEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result.BillingAmount = json.Number(amount)
	result.Features, result.Limits, err = repository.planFeatures(ctx, userID)
	return &result, err
}

func (repository *PostgresRepository) planFeatures(ctx context.Context, userID string) (map[string]bool, map[string]int, error) {
	rows, err := repository.db.Query(ctx, currentPlanFeaturesSQL, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	features := map[string]bool{}
	limits := map[string]int{}
	for rows.Next() {
		var code string
		var enabled bool
		var limit *int
		if err := rows.Scan(&code, &enabled, &limit); err != nil {
			return nil, nil, err
		}
		features[code] = enabled
		if limit != nil {
			limits[code] = *limit
		}
	}
	return features, limits, rows.Err()
}
