# WIP notes

## Historical checkpoints: Q10 through Q12 complete

Q4b added docs/deploy-reads.md with exact stage packaging/plan/apply commands, SSM parameter names only, both Cognito client checks requiring token_use=access, the GET cutover sequence, and per-route rollback guidance. tools/perf/measure-pooler-readonly.ps1 sets transaction read-only, checks that the role has no DML grants, and fixes pgbench concurrency at five. Its PowerShell syntax parses locally.

No AWS apply or production connection was performed. Cloudflare zone/route/worker configuration is absent from this checkout, so the mutation command, live canary mechanism, production origins, and rollback IDs remain NO VERIFICADO in the runbook.

Q6a commit b92c6d6 split Middleware.Execute (9 lines) from the execution flow and PostgreSQL adapter. A table test covers first execution, identical replay, payload conflict, and an operation error. Checks passed with the cached Go 1.24 Docker image: gofmt -l . empty, go vet ./... exit 0, go test -count=1 ./... passed. The host session has no Go executable on PATH.

Q8 source inspection is complete and committed in e8cb4c4. The owner resolved categories to POST only (no Go-only update/delete), approved atomic Go idempotency with exact monolith key/scope/hash/TTL/status/body contract and required failure/concurrency tests, and added quick-income to Q13. The atomic adapter follow-up is now implemented; Q9 is next.

The authorized idempotency follow-up keeps the opaque key unchanged, scopes by key/user/path, hashes raw request bytes, preserves status/body and the 24-hour default, and does not replace expired unique rows. PostgreSQL integration tests cover key-save rollback, one operation for concurrent identical Go requests, replay, and persisted contract fields.

Q9's Compose profile now starts separate migrated/seeded monolith and Go databases. The Docker run passed the existing 32/32 read baseline, the real monolith-to-Go idempotency replay case (same status/body), and both PostgreSQL atomicity cases. The detailed runbook is `tools/parity/README.md`; Q10 is next.

Q10 implements only `POST /api/v1/categories` in `cmd/categories-write`; the existing categories Lambda retains only GET. It uses the monolith's `system_defined=false`, response status/message, enum validation, and field error key. Docker parity passed 3/3 cases (create and two validation cases); full gofmt, vet, and test suite are green. Q11 is next.

The code preserves the known monolith ordering difference: Go includes the response row in the operation transaction, while the monolith saves it after the service returns. The owner-approved failure/concurrency divergence and mixed-backend canary race remain recorded in ADR-0006.

## Q13 complete: source parity and authorized conditional idempotency

Q13 commit 1 is `abc67d1`: Go matches the monolith at `POST /api/v1/tranfers` without idempotency or audit. The separate Q13 behavior commit adds Go idempotency only when `Idempotency-Key` is present; it uses the existing shared implementation. Without the header, the monolith parity test remains unchanged and checks response, rows, balances, key count and audit count.

Quick income/expense pass 8/8 isolated HTTP parity cases; transfers pass five no-key parity cases and one rollback case. Keyed transfer tests verify replay status/body, conflict on changed raw body, concurrent one-write behavior, exact `(key,user,path)` scope, SHA-256 raw-body hash, 24-hour TTL, persisted status/body, and absence of `Location` on replay. The Go-only crossed-transfer concurrency test passes. Q13 has 14/14 HTTP parity cases; Q10-Q13 total 46/46, plus Q9 cross-backend replay 1/1. Read baseline: 32/32.

The monolith route mismatch and conditional Go divergence are documented with source file/line references in ADR-0006 and `docs/refactor-findings.md`. Docker verification passed: `gofmt -l .` emitted no Go paths, `go vet ./...` emitted no diagnostics, and `go test -p 1 -count=1 ./...` passed. Production, AWS, Cloudflare, and live SES delivery remain NO VERIFICADO; Q20 later exercised the isolated monolith SES failure path.

## Q14 complete: least-privilege write role and Terraform

`docs/sql/bflow_go_rw.sql` revokes legacy broad grants, grants schema usage, then applies the exact table matrix derived from the write repositories, recurring transaction SQL, and idempotency cleanup. No sequence grants or DDL permissions are present. The parity Compose fixture applies this SQL after seeding the isolated Go database; the table-grant test verifies the complete allowed matrix, absence of other table grants, no sequence rights, and no elevated role/schema-create flags. Test setup and cleanup use the isolated admin URL; all application handlers and PostgreSQL idempotency tests use `bflow_go_rw`.

The full isolated Go suite passed, including 32/32 read baseline cases and 46/46 Q10-Q13 write cases using the limited role. Focused `tools/parity` and `internal/idempotency` tests also passed, including the grant matrix, replay, rollback, and concurrency cases. `terraform validate` passed after local `terraform init -backend=false -lockfile=readonly`; no plan or apply was run. Proposed write API limits are 5 requests/second and burst 10. AWS stage and Cloudflare remain NO VERIFICADO.

## Q14b complete: owner write deployment runbook

`docs/deploy-writes.md` lists the six stage SSM parameter names only, the owner-created Supabase login role and reviewed grants, package commands, account check, Terraform stage validate/plan/apply flow, Cognito access-token check, canary order beginning with categories and budgets, and per-route rollback procedure. The Terraform root also manages existing read functions and subscription webhook resources, so the owner must inspect the full plan. Cloudflare route mechanism, IDs, origins, and mutation command are explicitly NO VERIFICADO because this checkout has no Cloudflare configuration. No remote action was performed.

## Q15 complete: isolated idempotency maintenance

Read-only monolith audit confirmed `IdempotencyCleanupTask.java:27-32` runs `0 0 */4 * * *` and `RepositoryIdempotency.java:41` deletes records where `expiresAt < now`. `cmd/maintenance` implements that single-row-table cleanup through the existing `bflow_go_rw` delete grant; the isolated PostgreSQL test inserted one expired and one live row, ran with the limited role, deleted only the expired row, and passed. Terraform adds a maintenance Lambda with its own SSM/log IAM role and an EventBridge Scheduler using `cron(0 0/4 * * ? *)`, in state DISABLED. `terraform validate` passed. Invitation, hard account, Gmail OAuth, file, subscription, and in-memory rate-limit cleanup are documented as excluded; recurrence is Q16. The runbook now includes the maintenance SSM name and package.

## Q16 complete: recurring transaction worker

Audited `RecurringScheduler.java:20-25`, `RecurringExecutionService.java:99-150`, `RepositoryRecurringTransaction.java:29-42`, `RecurringTransactionExecutor.java:66-97,110-154,156-225`, and `ServiceExpense.newExpense` / `ServiceIncome.newIncome`. Go selects the same due set without imposing a new order, locks and rechecks each recurrence, creates the income/expense through the existing write service in that transaction, then advances its date and resets failure count/reason. Monthly/yearly advancement uses `platform/timex`; a caught-up recurrence posts once and advances beyond today. Failures roll back domain writes, are recorded separately, and deactivate after three attempts. Success leaves `last_failure_at` intact. Q20 adds the matching SES failure email after the failure record commits.

The isolated PostgreSQL suite ran with `bflow_go_rw`, not the admin connection for application writes. It passed two concurrent worker invocations with one income and one expense total, exact balance delta, recurrence flags and next-date advancement; checked inactive-account failure and pause after three attempts; and forced an advancement trigger failure to prove the movement and balance roll back while failure state commits separately. The full Compose parity run also passed the existing 32/32 read baseline and 46/46 Q10-Q13 write cases. No production connection or schedule enablement occurred.

`terraform/recurring.tf` adds the `bflow-recurring` Lambda and five-minute EventBridge schedule in `DISABLED`; `docs/deploy-writes.md` lists `/bflow/serverless/recurring/database-url`. Terraform validation passed. SSM contents, AWS/ECS schedule state, production volume and live handoff remain NO VERIFICADO. The schedule must stay disabled until ECS recurring execution is stopped, per ADR-0008.
## Q17 complete: final cutover plan

Added `docs/cutover-plan.md` with owner/agent responsibilities, preflight gates, the requested sequence (disable migrated monolith schedulers and ECS, enable the two AWS schedules, route remaining supported endpoints, verify, reverse), per-route rollback, and explicit NO VERIFICADO items. It blocks total ECS shutdown until endpoints and scheduled jobs outside Alcance 3 have a verified destination or an owner-approved retirement decision. Q6b and Q7 remain deferred. No production systems were touched.
## Q18 complete: versioned routes and endpoint source map

The Q18 snapshot had 102 operations. The reconciled `docs/v2-endpoint-map.json` now lists 101 logical operations: 68 implemented and 33 pending. Flags are derived from method/path; v2 transfer paths canonicalize to `/api/v2/transfers`, while the v1 alias remains `/api/v1/tranfers`. `platform/apigw.Normalize` keeps the incoming path but resolves `/api/v2/*` to the shared v1 RouteKey; tests cover category aliases, the transfer exception, and cookie prefix selection. Terraform expands implemented read/write routes to v2 using the same Lambda integrations. The JWT authorizer uses web, mobile, and bflow-mcp client IDs as separate variables. ADR-0009 records the cookie Path contract. Auth-session has 4/5 operations implemented; `/api/v2/auth/password` remains pending.

Checks: `gofmt -l .` empty; `go vet ./...` passed; `go test -p 1 -count=1 ./...` passed in Compose; Terraform 1.11.4 `fmt` and `validate` passed. Isolated parity remained at 32/32 read and 46/46 write cases; the suite required restarting only the local monolith containers because their in-memory rate limiter had been consumed by an earlier run. No production systems were accessed.

Stage Cognito client IDs, API Gateway routes, cookie behavior, and feature-flag integration are **NO VERIFICADO**.

## Q25 OCR cycle implemented locally

Added `files` and `receipts` API domains, presigned S3 upload from the dashboard,
signature/size/content-type verification, Rekognition moderation for images,
receipt registration, SQS request and result workers, asynchronous Textract
expense analysis with pagination, SNS-to-SQS delivery, retry/DLQ Terraform,
and confirmation through the transaction write service. The new files and
receipts packages have unit tests. Runtime grants for both tables are included
in `docs/sql/bflow_go_rw.sql`; live provider behavior remains **NO VERIFICADO**.

The former multipart `POST /api/v1/receipts/upload` path is replaced in the
frontend by `POST /api/v1/files/presigned-upload`, direct S3 PUT,
`POST /api/v1/files/{id}/complete`, and `POST /api/v1/receipts`. This keeps the
10 MiB upload outside the synchronous Lambda invocation payload. Other callers
still using the old multipart route need to move to this flow before ECS is
stopped. Terraform expects the existing private receipt bucket name through
`receipt_storage_bucket` and manages that bucket's CORS configuration for the
configured session origins. `go test -count=1 ./...`, `go vet ./...`, frontend
typecheck/build, and Terraform 1.9.8 validation passed locally. The existing
`scripts/check-go-size.sh` fails under the Compose `/bin/sh` because it uses a
redirection unsupported by its declared shell; it was not part of the OCR
changes. No cloud calls were made.
## Q19 complete: pending operation and job inventory

Added `docs/alcance4-inventario.md` from the `frontend-api` OpenAPI map, Java controllers/services/entities/repositories, the full `@Scheduled` search, and all SQS pollers. At the Q19 snapshot it listed 62 pending API operations and 14 jobs/pollers (2 implemented, 12 pending). The current map is 101 operations (68 implemented, 33 pending); the current job inventory is 14 (4 implemented, 10 pending) after receipt OCR. The page labels the detailed HTTP rows as a Q19 snapshot and points to the endpoint map for current status. No production or external service was accessed.

## Q20 complete: external effect ports and write retrofit

`internal/platform/effects` provides SES, FCM, S3 presign, Cognito admin,
notification-store and dispatch ports/adapters with fakes. ADR-0010 lists the
three new AWS SDK service modules and operations; FCM uses stdlib RS256/OAuth2
and the Firebase Admin Java retry contract. The original localized monolith
templates for group budget success and recurring failure are embedded. SES
budget email runs before transaction commit so provider failure rolls back the
expense and notification; FCM runs after commit. Recurring failure mail follows
the independently committed failure record. The map marks SES/FCM delivery for
the four expense routes **NO VERIFICADO**. Monolith audit found no matching
notifications for income writes or direct budget CRUD.

Docker parity passed: read baseline 32/32, Q10-Q13 writes 46/46, cross-backend
idempotency replay 1/1, and Q20 quick-expense SES failure rollback 1/1. Q20
compared the response, notification/audit rows, quick-expense row count, and
wallet balance against the monolith. The first whole-suite run hit the isolated
monolith's in-memory rate limiter; restarting only those two local containers
cleared it and the second full run passed. Unit tests for effects, transactions
and recurring passed. Terraform 1.11.4 `fmt` and `validate` passed. No AWS plan,
apply, production connection or real SES/FCM/S3/Cognito call was made; all live
provider delivery remains **NO VERIFICADO**.

## Reformat and coverage reconciliation (2026-12-28)

Reformatted `internal/session/handler.go`, `internal/wallets/invitations_repository.go`, and `internal/platform/effects/wallet_invitation_email.go`: no compressed Go statements remain, each file is under 300 lines, and no line exceeds 120 characters. Semicolons remain only in cookie syntax and cookie parsing. The endpoint map now counts account deletion and cancellation as pending under Q26, consistent with the total-migration decision. Current totals: 101 operations (68 implemented, 33 pending) and 14 jobs (4 implemented, 10 pending).

H0-H7 and M1-M7 are not defined in `docs/agent-brief.md`, `docs/WIP-NOTES.md`, or the other repository documentation; the tracked plan uses Q1-Q28. Their implementation status cannot be mapped without the source list or a definition of those IDs.

With Docker access enabled, `docker compose --profile test run --rm test` passes, `gofmt -l .` is empty, `go vet ./...` passes, and `bash scripts/check-go-size.sh` exits 0 (five files exceed the warning threshold but stay below 300 lines). The first test run exposed the invitation mailer method-name mismatch; the service and adapter now agree on `Send`, and the full suite passed again. `terraform fmt -check -recursive`, backend-disabled `terraform validate`, the Linux/ARM64 build of all 24 Lambda ZIPs, and all five migration-grant unit cases plus the grant checker pass. The generated `dist` and Terraform `.terraform` directories were removed after validation. The six requested noise paths were removed after their checks. Golangci lint v2.16.0 passed on Q22 Authentication; govulncheck remains for GitHub CI.

## Q22 Authentication closed in code

Read-only review of `AuthController.java`, `CognitoSessionService.java`,
`SessionEstablishRequest.java`, `SetPasswordRequest.java`, and
`CognitoAdminService.java` established the session/password contract. Go now
routes `/auth/session` instead of the former OAuth `/auth/session/exchange`,
checks the authorizer subject against the supplied ID token and Cognito's
refreshed tokens, returns existing cookies while access is valid for more than
30 seconds, and revokes/clears on logout. Restore/logout require an exact
allowed Origin. Cookie scope follows ADR-0009's version prefix. Password uses
the existing Cognito SDK module and the monolith's EXTERNAL_PROVIDER rule.

Terraform protects establish/password with the existing API authorizer,
registers restore/logout without it, and scopes `AdminGetUser` plus
`AdminSetUserPassword` to the configured user pool. `GetTokensFromRefreshToken`
and `RevokeToken` use the app client and refresh token; no additional IAM
actions were added. ADR-0012 records the decision and limits.

Fakes cover establishment, subject mismatch, refresh rotation, existing-token
restore, missing-refresh cookie clearing, trusted origins, logout despite
revocation failure, password validation/provider policy, and SDK adapter input
mapping. Authentication is 5/5 in the endpoint map; total code coverage is 69
implemented and 32 pending out of 101. Users remains 2/7: profile picture
upload/read and export are pending; deletion/cancellation remain in Q26.
Monolith HTTP parity using live Cognito tokens, deployed API Gateway authorizer,
AWS IAM behavior, and live Cognito calls remain **NO VERIFICADO**. No plan,
apply, deployment, or production connection was performed.

Final gates: `gofmt -l .` empty; `go vet ./...` passed; `go test -count=1 ./...`
passed, including `internal/archtest`; golangci-lint v2.16.0 formatter and
`run --new-from-rev=HEAD --timeout=5m` passed with 0 issues; Terraform 1.17.3
`fmt -check -recursive` and backend-disabled `validate` passed.
