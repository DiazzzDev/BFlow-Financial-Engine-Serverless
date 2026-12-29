# Production readiness: pending functionality

This matrix is derived from the current status fields in [`v2-endpoint-map.json`](v2-endpoint-map.json) and the job inventory in [`alcance4-inventario.md`](alcance4-inventario.md). A route marked implemented in that inventory still needs stage and production integration evidence; it does not prove deployment readiness.

## Pending HTTP operations

There are 33 pending operations out of 101 logical operations in the endpoint map (68 are marked implemented). The paths below are canonical v2 routes; v1 aliases are listed in the map.

| Area | Pending operation(s) | Count | Production work |
| --- | --- | ---: | --- |
| Authentication | `POST /api/v2/auth/password` | 1 | Implement Cognito password operation and verify authorization, validation, and response parity. |
| Users and account lifecycle | `GET /api/v2/users/{userId}/picture`; `PATCH /api/v2/users/me/picture`; `GET /api/v2/users/me/export`; `DELETE /api/v2/users/me`; `POST /api/v2/users/me/deletion/cancel` | 5 | Complete S3 ownership checks, export format, deletion/cancel state transitions, Cognito/S3 effects, retention, and recovery tests. Account deletion is intentionally a separate high-risk rollout. |
| Plans | `GET /api/v2/plans`; `GET /api/v2/plans/{id}` | 2 | Implement plan and feature reads with the current subscription contract and database authorization. |
| Subscriptions | `GET /api/v2/subscriptions`; `GET /api/v2/subscriptions/current`; `POST /api/v2/subscriptions/checkout`; `POST /api/v2/subscriptions/portal`; `PATCH /api/v2/subscriptions/{id}/cancel` | 5 | Finish checkout, portal, cancellation, and current/history responses; test payment state transitions and idempotency with the chosen provider. The map labels Wompi effects, while the independence notes say Wompi is retired and Polar is current; resolve that stale provider label before implementing these routes. |
| Recurring movements | `GET /api/v2/recurring`; `GET /api/v2/recurring/{id}`; `GET /api/v2/recurring/wallet/{walletId}`; `POST /api/v2/recurring`; `PUT /api/v2/recurring/{id}`; `DELETE /api/v2/recurring/{id}`; `PATCH /api/v2/recurring/{id}/activate`; `PATCH /api/v2/recurring/{id}/deactivate`; `PATCH /api/v2/recurring/{id}/end-date` | 9 | Wire CRUD routes to the existing worker, verify wallet membership and state rules, and prove scheduler cutover without running the monolith and Lambda workers simultaneously. |
| Transfers | `GET /api/v2/transfers`; `GET /api/v2/transfers/wallet/{walletId}` | 2 | Implement history/list queries and enforce access to both wallets in a transfer. |
| Storage | `GET /api/v2/files/{id}/download` | 1 | Add per-user authorization and validate presigned URL expiry, object existence, and orphan cleanup behavior. |
| CSV import | `POST /api/v2/import/csv` | 1 | Implement parsing, validation, transaction rollback, deduplication, and error parity for bulk financial writes. |
| Gmail integration | `GET /api/v2/integrations/gmail/status`; `GET /api/v2/integrations/gmail/connect`; `GET /api/v2/integrations/gmail/callback`; `GET /api/v2/integrations/gmail/imports`; `POST /api/v2/integrations/gmail/sync`; `DELETE /api/v2/integrations/gmail` | 6 | Implement OAuth state/token storage, sync/import status, revoke, queue retry and deduplication; prove imported transactions cannot duplicate. |
| Receipts | `POST /api/v2/receipts/upload` | 1 | Complete route wiring and validate presigned S3 upload through SQS, Textract result, confirmation, retries, and DLQ in stage. |
| **Total** | **33 pending operations** | **33** | **Reconcile this inventory against the current OpenAPI contract before cutover.** |

## Pending jobs and consumers

The inventory lists 14 monolith jobs/pollers: four have Go implementations (idempotency cleanup, recurring worker, and two OCR workers); these ten still need a Go destination or a documented retirement decision.

| Job / consumer | Observed trigger | Production requirement |
| --- | --- | --- |
| Wallet invitation expiration | Every 12 minutes | Migrate expiry transition and verify it does not revoke active invitations. |
| Mark overdue subscriptions | Every 15 minutes | Migrate status changes and verify access behavior. |
| Renewal reminders | Daily at 06:30 | Migrate mail/push and payment reminders with duplicate suppression; confirm provider strategy. |
| Reconcile pending activations | Every 15 minutes | Migrate provider reconciliation and transactional state updates. |
| Gmail automatic sync | Initial delay, then recurring | Implement token-safe sync scheduling and bounded retries. |
| Clean expired Gmail OAuth state | Daily at 03:20 | Remove expired state without affecting active OAuth flows. |
| Hard delete eligible accounts | Daily; accounts eligible after 30 days | Implement last: deletion is irreversible and touches Cognito, S3, shared financial history, and billing records. |
| Clean orphaned files | Every 12 hours | Delete only unreferenced objects and retain auditability. |
| Clean rate-limit buckets | Every 5 minutes | Migrate or replace in-memory bucket cleanup without resetting active limits. |
| Process Gmail import queue | SQS poller | Implement bounded consumption, retry/DLQ policy, and idempotent financial writes. |

## Release gates beyond code completion

- Reconcile the endpoint map against the authoritative OpenAPI contract; verify request/response parity and tenant authorization for each enabled route.
- Prove AWS integrations in staging: Cognito, PostgreSQL/SSM, S3, SES/FCM, SNS/SQS, Textract, and the selected payment provider.
- Complete migration ownership handoff, Terraform state bootstrap/import, least-privilege roles, protected `main`, production environment reviewers, and alarm email confirmation.
- Exercise the public canary, alarms, rollback, and the selected Cloudflare/API routing plan before stopping ECS. The repository does not contain evidence that those production actions have run.

See the [migration independence gap](migration-independence.md), [deployment runbook](deployment-pipeline.md), and [cutover plan](cutover-plan.md) for the operational dependencies.
