package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct{ database database }

// NewRepository creates the PostgreSQL repository for subscription APIs.
func NewRepository(database database) Repository { return &postgresRepository{database: database} }

// NewJobsRepository creates the PostgreSQL repository for subscription schedules.
func NewJobsRepository(database database) JobsRepository {
	return &postgresRepository{database: database}
}

// NewReminderWorkerRepository creates the persistence adapter for SQS reminders.
func NewReminderWorkerRepository(database database) ReminderWorkerRepository {
	return &postgresRepository{database: database}
}

func (repository *postgresRepository) List(ctx context.Context, userID string) ([]Item, error) {
	rows, err := repository.database.Query(ctx, `SELECT s.id::text,p.name,p.billing_period,s.provider,s.status,
		s.billing_amount::text,s.starts_at,s.ends_at,s.next_billing_at,s.trial_ends_at,s.current_period_end,s.cancel_at_period_end
		FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.user_id=$1::uuid ORDER BY s.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user subscriptions: %w", err)
	}
	defer rows.Close()
	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		var endsAt, nextBilling, trialEnd, periodEnd pgtype.Timestamptz
		if err := rows.Scan(&item.ID, &item.PlanName, &item.BillingPeriod, &item.Provider, &item.Status, &item.BillingAmount, &item.StartsAt, &endsAt, &nextBilling, &trialEnd, &periodEnd, &item.CancelAtPeriodEnd); err != nil {
			return nil, fmt.Errorf("scan user subscription: %w", err)
		}
		item.EndsAt = timePointer(endsAt)
		item.NextBillingAt = timePointer(nextBilling)
		item.TrialEndsAt = timePointer(trialEnd)
		item.CurrentPeriodEnd = timePointer(periodEnd)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user subscriptions: %w", err)
	}
	return items, nil
}

func (repository *postgresRepository) Current(ctx context.Context, userID string) (Current, error) {
	var result Current
	var trial, period pgtype.Timestamptz
	err := repository.database.QueryRow(ctx, `SELECT p.code,p.name,s.status,s.billing_amount::text,p.billing_period,s.trial_ends_at,s.current_period_end,s.cancel_at_period_end
		FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.user_id=$1::uuid AND s.status IN ('ACTIVE','PAST_DUE')
		ORDER BY CASE s.status WHEN 'ACTIVE' THEN 0 ELSE 1 END,s.created_at DESC LIMIT 1`, userID).
		Scan(&result.PlanCode, &result.PlanName, &result.Status, &result.BillingAmount, &result.BillingPeriod, &trial, &period, &result.CancelAtPeriodEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return Current{}, ErrNoCurrent
	}
	if err != nil {
		return Current{}, fmt.Errorf("load current subscription: %w", err)
	}
	result.TrialEndsAt = timePointer(trial)
	result.CurrentPeriodEnd = timePointer(period)
	result.Features = map[string]bool{}
	result.Limits = map[string]int{}
	rows, err := repository.database.Query(ctx, `SELECT f.code,pf.enabled,pf."limit" FROM plan_features pf JOIN features f ON f.id=pf.feature_id
		JOIN plans p ON p.id=pf.plan_id JOIN subscriptions s ON s.plan_id=p.id
		WHERE s.user_id=$1::uuid AND s.status=$2 AND s.id=(SELECT s2.id FROM subscriptions s2 WHERE s2.user_id=$1::uuid AND s2.status IN ('ACTIVE','PAST_DUE') ORDER BY CASE s2.status WHEN 'ACTIVE' THEN 0 ELSE 1 END,s2.created_at DESC LIMIT 1)`, userID, result.Status)
	if err != nil {
		return Current{}, fmt.Errorf("load current plan features: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var enabled bool
		var limit pgtype.Int4
		if err := rows.Scan(&code, &enabled, &limit); err != nil {
			return Current{}, fmt.Errorf("scan current plan feature: %w", err)
		}
		result.Features[code] = enabled
		if limit.Valid {
			result.Limits[code] = int(limit.Int32)
		}
	}
	if err := rows.Err(); err != nil {
		return Current{}, fmt.Errorf("iterate current plan features: %w", err)
	}
	return result, nil
}

func (repository *postgresRepository) CheckoutContext(ctx context.Context, userID, planID string) (User, Plan, error) {
	var user User
	var plan Plan
	err := repository.database.QueryRow(ctx, `SELECT u.id::text,u.email,p.id::text,p.code,p.name,p.price::text,p.billing_period
		FROM users u CROSS JOIN plans p WHERE u.id=$1::uuid AND p.id=$2::uuid`, userID, planID).Scan(&user.ID, &user.Email, &plan.ID, &plan.Code, &plan.Name, &plan.Price, &plan.BillingPeriod)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, Plan{}, ErrPlanNotFound
	}
	if err != nil {
		return User{}, Plan{}, fmt.Errorf("load checkout user and plan: %w", err)
	}
	return user, plan, nil
}

func (repository *postgresRepository) HasPending(ctx context.Context, userID, planID string) (bool, error) {
	var found bool
	err := repository.database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1::uuid AND plan_id=$2::uuid AND status IN ('PENDING_ACTIVATION','PAST_DUE'))`, userID, planID).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("check duplicate subscription: %w", err)
	}
	return found, nil
}

func (repository *postgresRepository) CreatePending(ctx context.Context, userID string, plan Plan, checkout Checkout, now time.Time) (string, error) {
	var id string
	err := repository.database.QueryRow(ctx, `INSERT INTO subscriptions(id,user_id,plan_id,status,billing_amount,starts_at,ends_at,auto_renew,provider,checkout_reference,checkout_url,created_at,updated_at)
		VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'PENDING_ACTIVATION',$3::numeric,$4,NULL,true,'polar',$5,$6,$4,$4) RETURNING id::text`, userID, plan.ID, plan.Price, now, checkout.ID, checkout.URL).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert pending subscription: %w", err)
	}
	return id, nil
}

func (repository *postgresRepository) PortalSubscription(ctx context.Context, userID string) (Record, error) {
	return repository.findRecord(ctx, `WHERE s.user_id=$1::uuid AND s.provider='polar' ORDER BY s.created_at DESC LIMIT 1`, userID)
}
func (repository *postgresRepository) CancelTarget(ctx context.Context, id string) (Record, error) {
	return repository.findRecord(ctx, `WHERE s.id=$1::uuid LIMIT 1`, id)
}
func (repository *postgresRepository) findRecord(ctx context.Context, clause string, args ...any) (Record, error) {
	var record Record
	var providerID, customerID pgtype.Text
	var trial, period pgtype.Timestamptz
	err := repository.database.QueryRow(ctx, `SELECT s.id::text,p.code,s.provider,s.status,s.user_id::text,s.provider_subscription_id,s.provider_customer_id,s.trial_ends_at,s.current_period_end FROM subscriptions s JOIN plans p ON p.id=s.plan_id `+clause, args...).Scan(&record.ID, &record.PlanCode, &record.Provider, &record.Status, &record.UserID, &providerID, &customerID, &trial, &period)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrSubscriptionNotFound
	}
	if err != nil {
		return Record{}, fmt.Errorf("load subscription: %w", err)
	}
	if providerID.Valid {
		record.ProviderSubscriptionID = &providerID.String
	}
	if customerID.Valid {
		record.ProviderCustomerID = &customerID.String
	}
	record.TrialEndsAt = timePointer(trial)
	record.CurrentPeriodEnd = timePointer(period)
	return record, nil
}

func (repository *postgresRepository) ApplyCancel(ctx context.Context, id string, now time.Time, accessEndsAt *time.Time) error {
	_, err := repository.database.Exec(ctx, `UPDATE subscriptions SET cancel_at_period_end=true,auto_renew=false,next_billing_at=COALESCE($3,next_billing_at),updated_at=$2 WHERE id=$1::uuid`, id, now, accessEndsAt)
	if err != nil {
		return fmt.Errorf("save Polar cancellation: %w", err)
	}
	return nil
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}
