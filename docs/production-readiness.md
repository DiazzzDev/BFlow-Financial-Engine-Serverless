# Production readiness: pending functionality

This matrix is derived from the current status fields in [`v2-endpoint-map.json`](v2-endpoint-map.json) and the job inventory in [`alcance4-inventario.md`](alcance4-inventario.md). A route marked implemented in that inventory still needs stage and production integration evidence; it does not prove deployment readiness.

## Pending HTTP operations

There are 17 pending operations out of 101 logical operations in the endpoint map (84 are marked implemented). The paths below are canonical v2 routes; v1 aliases are listed in the map. Q-A's eight operations and Q-B's nine recurring CRUD operations passed isolated HTTP and database parity. `GET /api/v2/transfers/{id}` remains pending: the previous map incorrectly marked it implemented although this repo has no handler or Terraform route.

| Area | Pending operation(s) | Count | Production work |
| --- | --- | ---: | --- |
| Users and account lifecycle | `GET /api/v2/users/{userId}/picture`; `PATCH /api/v2/users/me/picture`; `GET /api/v2/users/me/export`; `DELETE /api/v2/users/me`; `POST /api/v2/users/me/deletion/cancel` | 5 | Complete S3 ownership checks, export format, deletion/cancel state transitions, Cognito/S3 effects, retention, and recovery tests. Account deletion is intentionally a separate high-risk rollout. |
| Subscriptions | `GET /api/v2/subscriptions`; `GET /api/v2/subscriptions/current`; `POST /api/v2/subscriptions/checkout`; `POST /api/v2/subscriptions/portal`; `PATCH /api/v2/subscriptions/{id}/cancel` | 5 | Finish checkout, portal, cancellation, and current/history responses; test payment state transitions and idempotency with the chosen provider. The map labels Wompi effects, while the independence notes say Wompi is retired and Polar is current; resolve that stale provider label before implementing these routes. |
| Transfers | `GET /api/v2/transfers/{id}` | 1 | Implement the monolith's transfer lookup by ID and verify its owner check and response. |
| Gmail integration | `GET /api/v2/integrations/gmail/status`; `GET /api/v2/integrations/gmail/connect`; `GET /api/v2/integrations/gmail/callback`; `GET /api/v2/integrations/gmail/imports`; `POST /api/v2/integrations/gmail/sync`; `DELETE /api/v2/integrations/gmail` | 6 | Implement OAuth state/token storage, sync/import status, revoke, queue retry and deduplication; prove imported transactions cannot duplicate. |
| **Total** | **17 pending operations** | **17** | **Reconcile this inventory against the current OpenAPI contract before cutover.** |

## Completed HTTP slices

Q-B moved all nine recurring CRUD routes to `internal/recurringcrud`, separate
from the recurring execution worker. Isolated Docker parity compared status,
response JSON, authorization, and PostgreSQL state against the monolith. CRUD
does not write transactions or balances. The Java controller has no ShedLock;
the existing worker continues to use the shared `recurringTransactions` lock.
AWS routing and production cutover remain **NO VERIFICADO**.

## Pending jobs and consumers

The inventory lists 14 monolith jobs/pollers: six have Go implementations (idempotency cleanup, recurring worker, two OCR workers, wallet invitation expiry, and orphaned stored-file cleanup); seven still need a Go destination, and retirement of the rate-limit bucket cleanup is proposed for the ECS cutover.

| Job / consumer | Observed trigger | Production requirement |
| --- | --- | --- |
| Wallet invitation expiration | Lambda `bflow-maintenance`; every 12 minutes, schedule disabled | Isolated monolith parity confirmed the expired PENDING transition and leaves future invitations unchanged. AWS schedule remains disabled. |
| Mark overdue subscriptions | Every 15 minutes | Migrate status changes and verify access behavior. |
| Renewal reminders | Daily at 06:30 | Migrate mail/push and payment reminders with duplicate suppression; confirm provider strategy. |
| Reconcile pending activations | Every 15 minutes | Migrate provider reconciliation and transactional state updates. |
| Gmail automatic sync | Initial delay, then recurring | Implement token-safe sync scheduling and bounded retries. |
| Clean expired Gmail OAuth state | Daily at 03:20 | Remove expired state without affecting active OAuth flows. |
| Hard delete eligible accounts | Daily; accounts eligible after 30 days | Implement last: deletion is irreversible and touches Cognito, S3, shared financial history, and billing records. |
| Clean orphaned files | Lambda `bflow-maintenance`; every 12 hours, schedule disabled | Deletes only unreferenced objects and rows; durable `audit_records` plus structured IDs provide traceability. A referenced old PENDING file is preserved in Go, unlike the monolith; this requested divergence is covered by isolated parity. |
| Clean rate-limit buckets | Monolith until ECS cutover; retirement proposed | No Go schedule. API Gateway applies best-effort route-level throttling; it does not preserve monolith per-user buckets. See ADR-0003. |
| Process Gmail import queue | SQS poller | Implement bounded consumption, retry/DLQ policy, and idempotent financial writes. |

## Release gates beyond code completion

- Reconcile the endpoint map against the authoritative OpenAPI contract; verify request/response parity and tenant authorization for each enabled route.
- Prove AWS integrations in staging: Cognito, PostgreSQL/SSM, S3, SES/FCM, SNS/SQS, Textract, and the selected payment provider.
- Complete migration ownership handoff, Terraform state bootstrap/import, least-privilege roles, protected `main`, production environment reviewers, and alarm email confirmation.
- Exercise the public canary, alarms, rollback, and the selected Cloudflare/API routing plan before stopping ECS. The repository does not contain evidence that those production actions have run.

See the [migration independence gap](migration-independence.md), [deployment runbook](deployment-pipeline.md), and [cutover plan](cutover-plan.md) for the operational dependencies.
