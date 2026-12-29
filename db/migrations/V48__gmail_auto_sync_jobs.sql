CREATE TABLE IF NOT EXISTS gmail_auto_sync_jobs (
    idempotency_key VARCHAR(128) PRIMARY KEY,
    job_name VARCHAR(64) NOT NULL DEFAULT 'gmailAutoSync',
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    integration_id UUID NOT NULL REFERENCES gmail_integrations(id) ON DELETE CASCADE,
    wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    logical_run_id VARCHAR(64) NOT NULL,
    state VARCHAR(16) NOT NULL DEFAULT 'QUEUED'
        CHECK (state IN ('QUEUED', 'IN_PROGRESS', 'COMPLETED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (logical_run_id, user_id, integration_id)
);

CREATE INDEX IF NOT EXISTS idx_gmail_auto_sync_jobs_state
    ON gmail_auto_sync_jobs (state, updated_at);

GRANT SELECT, INSERT, UPDATE ON TABLE gmail_auto_sync_jobs TO bflow_go_rw;
GRANT SELECT ON TABLE gmail_auto_sync_jobs TO bflow_go_ro;
