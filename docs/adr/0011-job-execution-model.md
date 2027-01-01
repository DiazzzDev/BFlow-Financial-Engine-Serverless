# ADR-0011: job execution and coordination model

- **Status:** Accepted for current migrations; future design changes require
  separate parity and review.
- **Date:** 2026-12-29
- **Scope:** The eleven monolith methods protected by @SchedulerLock and their
  serverless destinations.

> This ADR records migration decisions, not current handler ownership. See
> [job ownership](../job-ownership.md) for this checkout and
> [production readiness](../production-readiness.md) for stage gates.

## Decisions

- Preserve each monolith @SchedulerLock name in Go. The shared database lock
  prevents overlap, but does not authorize enabling EventBridge while ECS still
  owns a job. Stop the monolith scheduler and wait for active executions before
  enabling its AWS schedule.
- Prefer a set-based database operation for simple cleanup jobs. Keep
  multi-row financial work isolated by recurrence/operation. Consider SQS
  fan-out only in a separate ADR after measuring limits and testing retries,
  idempotency, concurrency, and external effects.
- Keep rateLimitBucketCleanup in the monolith until ECS is stopped, then retire
  it. Do not create a Go schedule; API Gateway route throttling does not retain
  the monolith's per-user quota.
- Keep the Q-C file cleanup behavior documented in the current code/test
  evidence: Go deletes only files with no references in any state and writes
  an audit row per file. The monolith deletes old PENDING files even when
  referenced and does not write that audit row; unreferenced objects have the
  same outcome.

## Shared lock contract

V44 creates shedlock(name, lock_until, locked_at, locked_by)
(BFlow-Backend/src/main/resources/db/migration/V44__scheduled_task_locks.sql).
The monolith uses JdbcTemplateLockProvider with database time and a default
maximum lock duration of one hour. No scheduler annotation overrides the
default lock durations.

ShedLock inserts a row or updates it only after the existing lock expires. On
release it sets lock_until to the later of locked_at + lockAtLeastFor and
database time, filtered by name and locked_by. With the default zero
lockAtLeastFor, this releases at database time and leaves the row in place.

The Go runtime role bflow_go_rw needs SELECT, INSERT, and UPDATE on shedlock;
docs/sql/bflow_go_rw.sql grants these permissions only on that table. The
shared lock is additional protection, not a substitute for explicit scheduler
ownership and cutover.

## Approved recurring-worker difference J2

The Go recurring worker defaults to at most 500 rows per invocation
(RECURRING_MAX_PER_INVOCATION) and reserves ten seconds before the Lambda
deadline (RECURRING_DEADLINE_MARGIN). Rows are ordered by
next_execution_date, id; rows over the limit continue on the next tick. Each
recurrence has its own transaction. This differs from the monolith when the
backlog exceeds the limit or the Lambda deadline approaches. Keep the change in
a separate commit; it adds no SQS and changes no individual recurrence
behavior.

## Verification and limits

Local isolated tests verified recurring-worker limits/deadlines and two-way
ShedLock interoperability for recurringTransactions, idempotencyCleanup,
walletInvitationCleanup, and storedFileCleanup. The Q-C Docker probe compared
invitation and file cleanup transitions, rows, S3-stub objects, and audit
records. These checks used disposable databases and did not query AWS.

EventBridge remains DISABLED by default. Actual scheduler, lock, and schedule
state in AWS/ECS or production is NOT VERIFIED. See [ADR-0003](0003-read-api-edge.md)
for the rate-limit difference and [cutover plan](../cutover-plan.md) for the
ownership sequence.
