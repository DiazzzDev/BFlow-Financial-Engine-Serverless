-- Apply only to the isolated parity database or review for the production owner.
-- Remove historical broad grants before applying the exact application matrix.
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM bflow_go_rw;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM bflow_go_rw;

GRANT USAGE ON SCHEMA public TO bflow_go_rw;

GRANT SELECT, INSERT ON TABLE categories TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE stored_files TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE wallet_invitations TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE receipt_uploads TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE budgets TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE wallets TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE wallet_users TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE expenses TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE incomes TO bflow_go_rw;
GRANT SELECT, INSERT ON TABLE transfer TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE recurring_transactions TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE notifications TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE notification_device_tokens TO bflow_go_rw;
GRANT INSERT ON TABLE audit_records TO bflow_go_rw;
GRANT SELECT, INSERT, DELETE ON TABLE idempotency_keys TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE shedlock TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE users TO bflow_go_rw;
GRANT SELECT, INSERT ON TABLE user_roles TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE subscriptions TO bflow_go_rw;
GRANT SELECT, INSERT ON TABLE processed_payment_events TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE subscription_reminder_jobs TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE gmail_integrations TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE gmail_oauth_states TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE gmail_imports TO bflow_go_rw;
GRANT SELECT, INSERT, UPDATE ON TABLE gmail_auto_sync_jobs TO bflow_go_rw;
GRANT SELECT ON TABLE plans TO bflow_go_rw;
GRANT SELECT ON TABLE plan_features TO bflow_go_rw;
GRANT SELECT ON TABLE features TO bflow_go_rw;
