# Cutover plan: monolith ECS to serverless

**Status: prepared, not executed.** Do not stop ECS or change routes until all
exit gates are complete. The owner performs every AWS, Supabase, Cognito, and
Cloudflare action.

## Exit gates

The owner confirms that stage has the approved commit and Lambda packages, the
required SSM SecureString parameters, the limited database role, and an
authorizer accepting token_use=access tokens for web and mobile. Review the
full central Terraform plan, including read resources and subscription
integrations. Environment and parameter setup is in the
[deployment pipeline guide](deployment-pipeline.md). Never put secret values
in saved commands or tickets.

Resolve every blocker in [production readiness](production-readiness.md) and
review the [v2 route map](v2-endpoint-map.json) and [job ownership](job-ownership.md).
Every retained route and job needs a tested stage destination, including
authentication/users, subscriptions, files, Gmail, and imports. Legal, Contact,
and OCR have serverless code, but their real integrations still need
verification. Local parity is separate from CI. Do not declare cutover ready
until CI gates and external integration checks pass.

The agent prepares the commit SHA, runs gofmt, go vet, the Go suite, and
local parity, then provides the implemented route list and artifacts to build.
The owner reviews the saved plan from BFlow-Infrastructure's
deploy-serverless.yml workflow and approves it in the target environment.
The agent does not use production credentials or change Cloudflare.

## Cutover sequence

| Step | Owner | Agent |
|---|---|---|
| 1. Pause changes and stop migrated monolith schedulers. | Announce the maintenance window and use the approved write freeze. Disable RecurringScheduler, IdempotencyCleanupTask, WalletInvitationCleanupTask, StoredFileCleanupTask, GmailAutoSyncScheduler, GmailOAuthStateCleanupTask, flagOverdueSubscriptions, sendRenewalReminders, and reconcilePendingSubscriptions. Wait for active executions and messages to finish. Keep RateLimitCleanupTask until ECS is stopped. Run bflow-account-hard-deletion with dryRun=true; review IDs, rows, and objects before accepting any hard-delete plan in stage. | Provide schedules and code references; do not change remote schedulers. |
| 2. Stop monolith ECS. | After confirming no retained route depends on ECS, scale the service to zero and verify zero RUNNING tasks, health, and drained connections. This also retires RateLimitCleanupTask; Go has no equivalent schedule. API Gateway provides only best-effort per-route throttling, not independent per-user quotas or the monolith's IP fallback. Do not proceed while a public route still points to ECS. | Confirm which Go controllers exist and which are excluded; do not change the service or infrastructure. |
| 3. Enable serverless schedules. | Only after ECS jobs have stopped and in-flight executions have finished, use an approved BFlow-Infrastructure plan to enable bflow-idempotency-cleanup, bflow-recurring-transactions, bflow-wallet-invitation-cleanup, bflow-stored-file-cleanup, bflow-account-hard-deletion, bflow-flag-overdue-subscriptions, bflow-send-renewal-reminders, bflow-reconcile-pending-subscriptions, bflow-gmail-auto-sync, and bflow-gmail-oauth-state-cleanup. For hard deletion, review the dry run and 30-day window first; verify bflow_go_rw has SELECT, INSERT, UPDATE on shedlock. Review the full plan and verify schedules with aws scheduler list-schedules/get-schedule and invocations in CloudWatch. The shared shedlock adds exclusion; it does not replace this cutover. | Review the configuration and plan shared by the owner. Do not apply changes or enable schedules. All schedules start DISABLED; jobs keep the monolith lock names. See [job ownership](job-ownership.md) and [ADR-0011](adr/0011-job-execution-model.md). |
| 4. Route remaining traffic. | Move one route or small group at a time, with a canary and HTTPS check after each change. Migrate reads gradually, then writes in this order: categories → budgets → wallets → incomes → expenses → POST /api/v1/tranfers → recurring CRUD. Use the v2 map to confirm each handler, authorization rule, and status. Keep the prior origin for every rule. Keep excluded Go routes on an owner-verified destination or retire them; never route them to a Lambda without a handler. | Compare stage results with the known suite and review sanitized logs supplied by the owner. Do not change tenant rules. |
| 5. Verify after the cut. | Test routes with temporary tokens; confirm status/envelopes, permissions, canary reads and writes, balances, recurrence deduplication, cleanup execution, and CloudWatch errors. Observe agreed metrics and record acceptance. | Diagnose differences from sanitized logs and propose reviewed changes; do not repair production. |

## Scale ECS to zero

The owner gets the real names with aws ecs list-clusters and
aws ecs list-services --cluster <cluster-arn>, saves the desired count, and
confirms the task definition. In PowerShell, set the confirmed values in
$env:ECS_CLUSTER and $env:ECS_SERVICE:

```powershell
aws ecs update-service --cluster $env:ECS_CLUSTER --service $env:ECS_SERVICE --desired-count 0
aws ecs wait services-stable --cluster $env:ECS_CLUSTER --services $env:ECS_SERVICE
aws ecs describe-services --cluster $env:ECS_CLUSTER --services $env:ECS_SERVICE --query "services[0].{desired:desiredCount,running:runningCount,pending:pendingCount}"
```

Proceed only when desired=0, running=0, and pending=0, and no retained route or
job is served by ECS. To roll back, restore the saved desired count and affected
routes; disable serverless schedules before returning a job to the monolith.

The recurring schedule processes one occurrence per row and advances its date
in the same transaction as the financial movement. Keep evidence from initial
runs and verify balances and dates. Stop promotion and roll back on a duplicate
movement or unexpected balance.

## Rollback

**Canary failure before ECS stops:** return only the affected Cloudflare rule
to its previous monolith origin and repeat the public check. Keep other routes
as they are. Do not enable the monolith scheduler while its AWS schedule is
active.

**Failure after ECS stops or schedules are enabled:**

1. Set migrated AWS schedules to DISABLED with an approved plan and wait for
   in-flight invocations to finish. Do not re-enable the monolith scheduler yet.
2. Restore the approved ECS capacity, wait for health checks, and test the
   monolith origin directly.
3. Re-enable affected ECS schedulers only after confirming their AWS schedules
   remain DISABLED.
4. Return only affected Cloudflare rules to the monolith, in the same gradual
   order. Verify each public route and record status, time, and request ID.
5. If financial behavior differed, freeze further writes and preserve rows,
   balances, and logs for reconciliation. Do not delete or replay movements as
   part of rollback.

## Not verified

- Target AWS account/region, cluster and ECS service, running tasks, maintenance
  controls, endpoints, and actual schedule state.
- Cloudflare rules, precedence, canary, origins, and rollback commands. This
  checkout has no Cloudflare configuration or IDs.
- Final destination or retirement decision for routes marked pending/excluded
  in the v2 map, and for jobs that are not transferred. ECS cannot be fully
  retired until the owner resolves these.
- SSM parameters, stage resources, Cognito clients, production tests,
  recurrence backlog, post-cutover observation, and owner acceptance.
- Actual lock and schedule state in AWS/ECS. The Go/ShedLock contract test runs
  only in isolated Compose and does not authorize a production ownership change.
- accountHardDeletion has been tested against disposable PostgreSQL with S3 and
  Cognito fakes. Real identity, bucket encryption, Cognito deletion, external
  failures, and dry-run acceptance remain unverified in stage. rateLimitBucketCleanup
  is retired only when ECS stops; this accepts loss of the per-user quota while
  route throttling remains unmeasured.
