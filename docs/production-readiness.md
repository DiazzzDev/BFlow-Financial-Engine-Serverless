# Production readiness: pending functionality

This matrix is derived from the current status fields in [`v2-endpoint-map.json`](v2-endpoint-map.json) and the job inventory in [`alcance4-inventario.md`](alcance4-inventario.md). A route marked implemented in that inventory still needs stage and production integration evidence; it does not prove deployment readiness.

**Pipeline/production status:** Go and infrastructure CI do not receive AWS credentials. `deploy.yml` now preflights its environment inputs, state handoff, expected AWS account, and runtime parameter/secret metadata. The IAM policy specification is in [`pipeline-iam.md`](pipeline-iam.md), but no AWS role or production environment was exercised in this change. Staging role permissions and apply, production approvals, state import, and runtime secret availability remain **NO VERIFICADO**; a green repository gate is not production readiness.

## Parity exceptions and stage-dependent operations

There are 9 operations without full Docker parity out of 101. The Q-D checker finds Go and Terraform v1/v2 route evidence for all 101, and 92 have a parity case recorded as executed against the isolated monolith on 2026-12-30. Four auth routes have a static comparison for validation/rejection paths but remain partial because successful flows require Cognito. Five Q26 account routes are implemented and tested locally with fakes, but have no monolith HTTP parity case by design. The paths below are canonical v2 routes; v1 aliases are listed in the map.

| Area | Operation(s) without full cross-backend parity | Count | Production work |
| --- | --- | ---: | --- |
| Authentication flows with partial parity | `POST /api/v2/auth/session`; `POST /api/v2/auth/session/restore`; `POST /api/v2/auth/session/logout`; `POST /api/v2/auth/password` | 4 | Static Docker cases compare validation/rejection behavior; successful Cognito effects use fakes and require a synthetic-user stage check. |
| Users and account lifecycle (Q26) | `GET /api/v2/users/{userId}/picture`; `PATCH /api/v2/users/me/picture`; `GET /api/v2/users/me/export`; `DELETE /api/v2/users/me`; `POST /api/v2/users/me/deletion/cancel` | 5 | Local PostgreSQL/fake tests pass; monolith HTTP parity and AWS execution are **NO VERIFICADO**. Routes remain disabled. See [account deletion](account-deletion.md). |
| **Total** | **9 exceptions without full cross-backend parity** | **9** | **92/101 have executed Docker parity; 4 are partial and 5 have documented local-only exceptions.** |

The checker distinguishes the 96 static parity cases from the 92 marked as
executed in the latest local Docker run. The four partial cases are the auth
operations above; the other five documented exceptions are Q26. GitHub CI
checks static case presence and exception evidence but cannot attest that the
isolated monolith ran during that CI run.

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

`GET /api/v2/transfers/{id}` resolves by transfer ID and authenticated owner.
Its isolated integration case compares the owned and outsider responses with
the monolith. The Q-D checker runs in Infrastructure CI and guards the route
in Go, Terraform v1/v2, and a parity test case.

## Pending jobs and consumers

The inventory lists 14 monolith jobs/pollers: Go code exists for 13, including account hard deletion and the three queue consumers; `rateLimitBucketCleanup` has no Go schedule and is retired at the ECS cutover. Docker behavior parity is recorded for the two Q-C cleanup jobs and three Q23 subscription jobs; ShedLock interoperability was separately tested for `recurringTransactions` and `idempotencyCleanup`. Gmail connected-account flows and Q26 still lack full monolith job parity. Every EventBridge schedule remains `DISABLED` until the owner enables it.

| Job / consumer | Observed trigger | Production requirement |
| --- | --- | --- |
| Wallet invitation expiration | Lambda `bflow-maintenance`; every 12 minutes, schedule disabled | Isolated monolith parity confirmed the expired PENDING transition and leaves future invitations unchanged. AWS schedule remains disabled. |
| Gmail automatic sync | Lambda producer → FIFO SQS per user → Lambda consumer; 10-minute schedule disabled | Isolated code path implemented; OAuth/Gmail/SQS providers and job parity with connected accounts remain **NO VERIFICADO**. Maximum consumer concurrency is 5. |
| Clean expired Gmail OAuth state | Lambda `bflow-gmail-jobs`; daily at 03:20, schedule disabled | Set-based deletion implemented; live provider and AWS schedule remain **NO VERIFICADO**. |
| Hard delete eligible accounts | Daily at 03:00; eligible after 30 days; Lambda schedule `DISABLED` | Q26 uses `accountHardDeletion` and a database-only dry-run; local PostgreSQL/fake tests pass. Cognito/S3 behavior in AWS and monolith job parity remain **NO VERIFICADO**. |
| Clean orphaned files | Lambda `bflow-maintenance`; every 12 hours, schedule disabled | Deletes only unreferenced objects and rows; durable `audit_records` plus structured IDs provide traceability. A referenced old PENDING file is preserved in Go, unlike the monolith; this requested divergence is covered by isolated parity. |
| Rate-limit bucket cleanup | Monolith until ECS cutover; then retired | No Go schedule. API Gateway can apply best-effort stage/route limits, but they are shared and do not preserve Bucket4j's 100-token/3-minute per-user quota or its IP fallback. See ADR-0003. |
| Process Gmail import queue | Lambda `bflow-gmail-import`; SQS batch 5, DLQ after five receives | Financial writes and import completion share a transaction; Gmail/SQS/Textract delivery remains **NO VERIFICADO**. |
| Process receipt OCR request | Lambda `bflow-receipt-ocr-request`; SQS event source mapping | Handler and mapping are present; delivery through real SQS/S3 remains **NO VERIFICADO**. |
| Process receipt OCR result | Lambda `bflow-receipt-ocr-result`; SNS/Textract/SQS event source mapping | Handler and mapping are present; delivery through real SNS/Textract/SQS remains **NO VERIFICADO**. |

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
