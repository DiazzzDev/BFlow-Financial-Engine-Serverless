# Job ownership and coordination

This document describes job ownership in this checkout. It does not prove the
remote state of ECS, EventBridge, or production.

| Job | Serverless owner in this repo | Shared lock | EventBridge |
|---|---|---|---|
| recurringTransactions | Lambda bflow-recurring | recurringTransactions | bflow-recurring-transactions; DISABLED by default |
| idempotencyCleanup | Lambda bflow-maintenance | idempotencyCleanup | bflow-idempotency-cleanup; DISABLED by default |
| rateLimitBucketCleanup | Monolith until ECS stops; retired at cutover | No Go lock | No Go schedule; API Gateway provides only best-effort shared per-route throttling |
| accountHardDeletion | Lambda bflow-maintenance after authorized cutover | accountHardDeletion | bflow-account-hard-deletion; DISABLED by default; dry-run available |
| gmailOAuthStateCleanup | Lambda bflow-gmail-jobs | gmailOAuthStateCleanup | bflow-gmail-oauth-state-cleanup; DISABLED by default |
| gmailAutoSync | Lambda bflow-gmail-jobs produces one message per user; bflow-gmail-auto-sync consumes FIFO | gmailAutoSync on producer | bflow-gmail-auto-sync; DISABLED by default; maximum concurrency 5 |
| gmailImport | Consumer bflow-gmail-import of bflow-gmail-imports | No ShedLock; deduplicates with gmail_imports row and transactional claim | SQS with DLQ and maximum five receives |
| receiptOcrRequest | Lambda bflow-receipt-ocr-request | No ShedLock; SQS delivers and retries | Event Source Mapping; AWS SQS/S3 NOT VERIFIED |
| receiptOcrResult | Lambda bflow-receipt-ocr-result | No ShedLock; idempotent by receipt state | Event Source Mapping; AWS SNS/Textract/SQS NOT VERIFIED |
| walletInvitationCleanup | Lambda bflow-maintenance | walletInvitationCleanup | bflow-wallet-invitation-cleanup; DISABLED by default |
| storedFileCleanup | Lambda bflow-maintenance | storedFileCleanup | bflow-stored-file-cleanup; DISABLED by default |
| flagOverdueSubscriptions | Lambda bflow-subscriptions-jobs | flagOverdueSubscriptions | bflow-flag-overdue-subscriptions; DISABLED by default |
| sendRenewalReminders | Lambda bflow-subscriptions-jobs and worker bflow-subscription-reminders | sendRenewalReminders on producer | bflow-send-renewal-reminders; DISABLED by default; SQS FIFO, consumer limited to 5 |
| reconcilePendingSubscriptions | Lambda bflow-subscriptions-jobs | reconcilePendingSubscriptions | bflow-reconcile-pending-subscriptions; DISABLED by default |

Go and Spring use the same database table shedlock; the name column must match
exactly. The runtime role bflow_go_rw needs SELECT, INSERT, and UPDATE on that
table to acquire and release locks. docs/sql/bflow_go_rw.sql grants these
permissions only on shedlock. A shared lock is extra overlap protection; it
does not change ownership or replace explicitly stopping the monolith schedule.
storedFileCleanup selects only expired files without references from expenses,
incomes, or receipt_uploads; each deletion writes an audit_records row
correlated by ID.

The central
[BFlow-Infrastructure serverless stack](https://github.com/DiazzzDev/BFlow-Infrastructure/tree/main/stacks/serverless/production)
declares schedules as DISABLED by default. The owner may enable each schedule
only after stopping its monolith equivalent and confirming that its executions
have ended. SQS consumers may exist beforehand; a disabled schedule produces no
new messages. Do not enable a schedule merely because a shared lock exists.

Before migrating a remaining monolith job or consumer:

1. Keep its exact @SchedulerLock name in Go.
2. Record filters, ordering, external effects, limits, and error behavior in an
   ADR.
3. Compare behavior with the monolith in the isolated Docker harness.
4. Keep architecture changes separate from approved behavior changes.
5. Enable EventBridge only during the owner-approved cutover.

The Gmail auto-sync fan-out uses a persistent per-run/user/integration key in
gmail_auto_sync_jobs (V48, serverless only), SQS FIFO with MessageGroupId=user_id,
a DLQ after five receives, and maximum concurrency 5. The consumer looks back
one day and processes at most 100 messages. gmail_imports prevents duplicate
financial imports for the same email. Gmail and AWS state remains NOT VERIFIED.

rateLimitBucketCleanup remains in the monolith until ECS stops and is retired
at that cut. Go has no equivalent schedule. API Gateway throttles per route on
a best-effort basis and may return 429, but it does not assign each user 100
tokens every three minutes or preserve the monolith's IP fallback. Accepting
this difference does not authorize cutover or replace stage verification.
Q26 adds the hard-delete worker; its schedule also starts DISABLED, uses the
shared lock, and provides dryRun to review the planned rows and objects.
gmailAutoSync's lock protects the producer; persistent per-user state and
email-level uniqueness deduplicate work.

References: [ADR-0011](adr/0011-job-execution-model.md),
[cutover plan](cutover-plan.md), and [ADR-0003](adr/0003-read-api-edge.md).
