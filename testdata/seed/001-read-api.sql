-- Synthetic, deterministic read-path fixtures. Apply only after Flyway in the
-- disposable isolated parity database. No production or personal data.

INSERT INTO users (
    id, email, name, name_source, picture_source, language, email_verified,
    cognito_sub, status, is_system_account, created_at, updated_at
) VALUES
    ('00000000-0000-4000-8000-000000000101', 'parity-owner@example.test',
     'Parity Owner', 'USER', 'NONE', 'ES', true, 'parity-owner', 'ACTIVE',
     false, now(), now()),
    ('00000000-0000-4000-8000-000000000102', 'parity-member@example.test',
     'Parity Member', 'USER', 'NONE', 'EN', true, 'parity-member', 'ACTIVE',
     false, now(), now()),
    ('00000000-0000-4000-8000-000000000103', 'parity-outsider@example.test',
     'Parity Outsider', 'USER', 'NONE', 'ES', true, 'parity-outsider', 'ACTIVE',
     false, now(), now()),
    ('00000000-0000-4000-8000-000000000104', 'parity-suspended@example.test',
     'Parity Suspended', 'USER', 'NONE', 'ES', true, 'parity-suspended',
     'SUSPENDED', false, now(), now()),
    ('00000000-0000-4000-8000-000000000105', 'parity-pending@example.test',
     'Parity Pending Deletion', 'USER', 'NONE', 'ES', true, 'parity-pending',
     'PENDING_DELETION', false, now(), now())
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (user_id, role) VALUES
    ('00000000-0000-4000-8000-000000000101', 'ROLE_USER'),
    ('00000000-0000-4000-8000-000000000102', 'ROLE_USER'),
    ('00000000-0000-4000-8000-000000000103', 'ROLE_USER'),
    ('00000000-0000-4000-8000-000000000104', 'ROLE_USER'),
    ('00000000-0000-4000-8000-000000000105', 'ROLE_USER')
ON CONFLICT (user_id, role) DO NOTHING;

INSERT INTO wallets (
    id, name, description, currency, balance, initial_value,
    created_at, updated_at, version
) VALUES
    ('00000000-0000-4000-8000-000000000201', 'Parity Shared Wallet',
     'Synthetic shared-wallet fixture', 'USD', 1425.00, 1000.00,
     now(), now(), 0),
    ('00000000-0000-4000-8000-000000000202', 'Parity Outsider Wallet',
     'Synthetic wallet not shared with the requester', 'USD', 200.00, 200.00,
     now(), now(), 0)
ON CONFLICT (id) DO NOTHING;

INSERT INTO wallet_users (id, wallet_id, user_id, role, created_at, is_default)
VALUES
    ('00000000-0000-4000-8000-000000000211',
     '00000000-0000-4000-8000-000000000201',
     '00000000-0000-4000-8000-000000000101', 'OWNER', now(), true),
    ('00000000-0000-4000-8000-000000000212',
     '00000000-0000-4000-8000-000000000201',
     '00000000-0000-4000-8000-000000000102', 'MEMBER', now(), false),
    ('00000000-0000-4000-8000-000000000213',
     '00000000-0000-4000-8000-000000000202',
     '00000000-0000-4000-8000-000000000103', 'OWNER', now(), true)
ON CONFLICT (wallet_id, user_id) DO NOTHING;

INSERT INTO categories (id, name, type, system_defined, icon, color, created_at)
VALUES
    ('00000000-0000-4000-8000-000000000301', 'Parity Food', 'EXPENSE',
     false, 'food', '#345678', now()),
    ('00000000-0000-4000-8000-000000000302', 'Parity Salary', 'INCOME',
     false, 'salary', '#123456', now())
ON CONFLICT (id) DO NOTHING;

INSERT INTO expenses (
    id, title, description, amount, date, wallet_id, category_id, user_id,
    source, created_at, edit_count, categorization_changes, auto_generated,
    recurring, is_default
) VALUES (
    '00000000-0000-4000-8000-000000000401', 'Parity Groceries',
    'Synthetic expense for read parity',
    25.00, timezone('America/El_Salvador', now())::date,
    '00000000-0000-4000-8000-000000000201',
    '00000000-0000-4000-8000-000000000301',
    '00000000-0000-4000-8000-000000000101',
    'manual', now(), 0, 0, false, false, false
) ON CONFLICT (id) DO NOTHING;

INSERT INTO incomes (
    id, title, description, amount, date, wallet_id, category_id, user_id,
    source, created_at, edit_count, categorization_changes, auto_generated,
    recurring
) VALUES (
    '00000000-0000-4000-8000-000000000501', 'Parity Salary',
    'Synthetic income for read parity',
    500.00, timezone('America/El_Salvador', now())::date,
    '00000000-0000-4000-8000-000000000201',
    '00000000-0000-4000-8000-000000000302',
    '00000000-0000-4000-8000-000000000102',
    'manual', now(), 0, 0, false, false
) ON CONFLICT (id) DO NOTHING;

INSERT INTO transfer (
    id, from_wallet_id, to_wallet_id, amount, description, status, user_id,
    created_at
) VALUES (
    '00000000-0000-4000-8000-000000000601',
    '00000000-0000-4000-8000-000000000201',
    '00000000-0000-4000-8000-000000000202',
    50.00, 'Synthetic cross-wallet transfer', 'COMPLETED',
    '00000000-0000-4000-8000-000000000101', now()
) ON CONFLICT (id) DO NOTHING;

INSERT INTO budgets (
    id, wallet_id, user_id, period, amount, currency, threshold_warning,
    threshold_critical, start_date, scope, category_id, last_alert_status,
    created_at, updated_at
) VALUES
    ('00000000-0000-4000-8000-000000000701',
     '00000000-0000-4000-8000-000000000201',
     '00000000-0000-4000-8000-000000000101', 'MONTHLY', 1000.00, 'USD',
     80, 90, date_trunc('month', timezone('America/El_Salvador', now()))::date,
     'WALLET', null, 'OK', now(), now()),
    ('00000000-0000-4000-8000-000000000702',
     '00000000-0000-4000-8000-000000000201',
     '00000000-0000-4000-8000-000000000102', 'MONTHLY', 500.00, 'USD',
     80, 90, date_trunc('month', timezone('America/El_Salvador', now()))::date,
     'WALLET', null, 'OK', now(), now()),
    ('00000000-0000-4000-8000-000000000703', null,
     '00000000-0000-4000-8000-000000000101', 'MONTHLY', 300.00, 'USD',
     80, 90, date_trunc('month', timezone('America/El_Salvador', now()))::date,
     'CATEGORY_GLOBAL', '00000000-0000-4000-8000-000000000301', 'OK',
     now(), now())
ON CONFLICT (id) DO NOTHING;

INSERT INTO notifications (
    id, user_id, type, title, message, "read", created_at, reference_id
) VALUES
    ('00000000-0000-4000-8000-000000000801',
     '00000000-0000-4000-8000-000000000101', 'BUDGET_WARNING',
     'Parity notification', 'Synthetic owner notification', false, now(), null),
    ('00000000-0000-4000-8000-000000000802',
     '00000000-0000-4000-8000-000000000102', 'WALLET_INVITATION',
     'Parity invitation', 'Synthetic member notification', false, now(),
     '00000000-0000-4000-8000-000000000212')
ON CONFLICT (id) DO NOTHING;

-- UUID 00000000-0000-4000-8000-000000000299 intentionally has no wallet row.
-- Use it for both absent and permanently deleted wallet denial cases. Current
-- monolith wallet deletion is hard-delete; WalletRole has no READ_ONLY value.

CREATE TABLE IF NOT EXISTS notification_device_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    platform VARCHAR(20) NOT NULL CHECK (platform IN ('WEB', 'ANDROID', 'IOS')),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_notification_device_tokens_token
    ON notification_device_tokens (token);
CREATE INDEX IF NOT EXISTS idx_notification_device_tokens_user_enabled
    ON notification_device_tokens (user_id, enabled);
