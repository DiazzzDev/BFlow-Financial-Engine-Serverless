# Production readiness: pending functionality

This matrix is derived from the current status fields in [`v2-endpoint-map.json`](v2-endpoint-map.json) and the job inventory in [`alcance4-inventario.md`](alcance4-inventario.md). A route marked implemented in that inventory still needs stage and production integration evidence; it does not prove deployment readiness.

**Pipeline/production status:** Go and infrastructure CI do not receive AWS credentials. `deploy.yml` now preflights its environment inputs, state handoff, expected AWS account, and runtime parameter/secret metadata. The IAM policy specification is in [`pipeline-iam.md`](pipeline-iam.md), but no AWS role or production environment was exercised in this change. Staging role permissions and apply, production approvals, state import, and runtime secret availability remain **NO VERIFICADO**; a green repository gate is not production readiness.

## Pending HTTP operations

There are 6 pending operations out of 101 logical operations in the endpoint map (95 are marked implemented). The paths below are canonical v2 routes; v1 aliases are listed in the map. Q-A's eight operations, Q-B's nine recurring CRUD operations, Q23's five subscription operations, and Q25's six Gmail routes have isolated HTTP parity in their tested cases. `GET /api/v2/transfers/{id}` remains pending: this repo has no handler or Terraform route.

| Area | Pending operation(s) | Count | Production work |
| --- | --- | ---: | --- |
| Users and account lifecycle | `GET /api/v2/users/{userId}/picture`; `PATCH /api/v2/users/me/picture`; `GET /api/v2/users/me/export`; `DELETE /api/v2/users/me`; `POST /api/v2/users/me/deletion/cancel` | 5 | Complete S3 ownership checks, export format, deletion/cancel state transitions, Cognito/S3 effects, retention, and recovery tests. Account deletion is intentionally a separate high-risk rollout. |
| Transfers | `GET /api/v2/transfers/{id}` | 1 | Implement the monolith's transfer lookup by ID and verify its owner check and response. |
| **Total** | **6 pending operations** | **6** | **Reconcile this inventory against the current OpenAPI contract before cutover.** |

## Completed HTTP slices

Q-B moved all nine recurring CRUD routes to `internal/recurringcrud`, separate
from the recurring execution worker. Isolated Docker parity compared status,
response JSON, authorization, and PostgreSQL state against the monolith. CRUD
does not write transactions or balances. The Java controller has no ShedLock;
the existing worker continues to use the shared `recurringTransactions` lock.
AWS routing and production cutover remain **NO VERIFICADO**.

Q23 implements the five subscription routes with Polar checkout, customer portal,
and cancellation. Isolated Docker parity compared their HTTP responses and the
subscription jobs' database effects with the monolith. The signed Polar webhook
also passed v2 Go versus v1 monolith state parity, including duplicate delivery.
Wompi is retired. Polar, SES, FCM, SQS delivery, and AWS stage/production remain
**NO VERIFICADO**.

Q25 implements all six Gmail integration routes, the OAuth state cleanup job,
the `gmailAutoSync` producer and its FIFO consumer, and the SQS email-import
consumer. Isolated Docker parity compares the six HTTP responses for a
disconnected account (including OAuth connect/callback and sync rejection) and
checks state creation; fake-based tests check the monolith KMS ciphertext
contract. The connected-account auto-sync and import-to-transaction jobs have
unit coverage but no cross-backend parity, so they remain **implementado, sin
paridad**. `gmail_auto_sync_jobs` is serverless-only V48. The KMS alias and
context match the monolith source, but decrypting an existing account ciphertext,
Google OAuth/Gmail API, SQS, S3, Textract, SNS, SES/FCM, and AWS stage remain
**NO VERIFICADO**. Both Gmail EventBridge schedules remain `DISABLED`.

## Pending jobs and consumers

The inventory lists 14 monolith jobs/pollers: 12 have Go implementations (idempotency cleanup, recurring worker, two OCR workers, wallet invitation expiry, orphaned stored-file cleanup, overdue subscription marking, renewal reminder fan-out, pending subscription reconciliation, Gmail auto-sync and OAuth cleanup); one still needs a Go destination, and retirement of the rate-limit bucket cleanup is proposed for the ECS cutover. Every EventBridge schedule remains `DISABLED` until the owner enables it.

| Job / consumer | Observed trigger | Production requirement |
| --- | --- | --- |
| Wallet invitation expiration | Lambda `bflow-maintenance`; every 12 minutes, schedule disabled | Isolated monolith parity confirmed the expired PENDING transition and leaves future invitations unchanged. AWS schedule remains disabled. |
| Gmail automatic sync | Lambda producer → FIFO SQS per user → Lambda consumer; 10-minute schedule disabled | Isolated code path implemented; OAuth/Gmail/SQS providers and job parity with connected accounts remain **NO VERIFICADO**. Maximum consumer concurrency is 5. |
| Clean expired Gmail OAuth state | Lambda `bflow-gmail-jobs`; daily at 03:20, schedule disabled | Set-based deletion implemented; live provider and AWS schedule remain **NO VERIFICADO**. |
| Hard delete eligible accounts | Daily; accounts eligible after 30 days | Implement last: deletion is irreversible and touches Cognito, S3, shared financial history, and billing records. |
| Clean orphaned files | Lambda `bflow-maintenance`; every 12 hours, schedule disabled | Deletes only unreferenced objects and rows; durable `audit_records` plus structured IDs provide traceability. A referenced old PENDING file is preserved in Go, unlike the monolith; this requested divergence is covered by isolated parity. |
| Rate-limit bucket cleanup | Monolith until ECS cutover; retirement proposed | No Go schedule. API Gateway applies best-effort route-level throttling; it does not preserve monolith per-user buckets. See ADR-0003. |
| Process Gmail import queue | Lambda `bflow-gmail-import`; SQS batch 5, DLQ after five receives | Financial writes and import completion share a transaction; Gmail/SQS/Textract delivery remains **NO VERIFICADO**. |

The three subscription jobs use their monolith ShedLock names and have isolated
Docker parity against the real scheduler beans. Their EventBridge schedules are
declared disabled in Terraform. The reminder producer and worker code are
present; delivery through AWS SQS/SES/FCM has not been verified.

## Release gates beyond code completion

- Reconcile the endpoint map against the authoritative OpenAPI contract; verify request/response parity and tenant authorization for each enabled route.
- Prove AWS integrations in staging: Cognito, PostgreSQL/SSM, S3, SES/FCM, SNS/SQS, Textract, and the selected payment provider.
- Complete migration ownership handoff, Terraform state bootstrap/import, least-privilege roles, protected `main`, production environment reviewers, and alarm email confirmation.
- Exercise the public canary, alarms, rollback, and the selected Cloudflare/API routing plan before stopping ECS. The repository does not contain evidence that those production actions have run.

See the [migration independence gap](migration-independence.md), [deployment runbook](deployment-pipeline.md), and [cutover plan](cutover-plan.md) for the operational dependencies.
