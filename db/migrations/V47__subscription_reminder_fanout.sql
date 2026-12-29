CREATE TABLE IF NOT EXISTS subscription_reminder_jobs (
    idempotency_key VARCHAR(255) PRIMARY KEY,
    job_name VARCHAR(64) NOT NULL DEFAULT 'sendRenewalReminders',
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    next_billing_at TIMESTAMPTZ NOT NULL,
    billing_period VARCHAR(16) NOT NULL CHECK (billing_period IN ('MONTHLY', 'YEARLY')),
    logical_run_id VARCHAR(64) NOT NULL,
    state VARCHAR(16) NOT NULL DEFAULT 'QUEUED'
        CHECK (state IN ('QUEUED', 'IN_PROGRESS', 'COMPLETED', 'REVIEW')),
    checkout_state VARCHAR(16) NOT NULL DEFAULT 'NOT_REQUIRED'
        CHECK (checkout_state IN ('NOT_REQUIRED', 'PENDING', 'IN_PROGRESS', 'COMPLETED', 'REVIEW')),
    checkout_url TEXT,
    checkout_subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL,
    email_state VARCHAR(16) NOT NULL DEFAULT 'PENDING'
        CHECK (email_state IN ('PENDING', 'IN_PROGRESS', 'COMPLETED', 'REVIEW')),
    notification_state VARCHAR(16) NOT NULL DEFAULT 'PENDING'
        CHECK (notification_state IN ('PENDING', 'IN_PROGRESS', 'COMPLETED', 'REVIEW')),
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_subscription_reminder_jobs_state
    ON subscription_reminder_jobs (state, updated_at);

GRANT SELECT, UPDATE ON TABLE subscriptions TO bflow_go_rw;
GRANT SELECT, INSERT ON TABLE processed_payment_events TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE subscription_reminder_jobs TO bflow_go_rw;
GRANT SELECT ON TABLE subscription_reminder_jobs TO bflow_go_ro;
