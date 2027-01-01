# ADR-0008: recurring transaction worker

- **Status:** Accepted for Q16; AWS schedule created DISABLED.
- **Date:** 2026-12-24

## Monolith evidence

- RecurringScheduler runs every five minutes and uses the ShedLock name
  recurringTransactions (BFlow-Backend/.../RecurringScheduler.java:20-25).
- RecurringExecutionService selects due rows and isolates each execution so
  later rows continue after a failure (:99-113). It records failures and then
  attempts to send an email (:122-150).
- RepositoryRecurringTransaction selects active rows due by today whose end
  date is absent or not before today. findByIdForUpdate uses
  PESSIMISTIC_WRITE (../BFlow-Backend/.../RepositoryRecurringTransaction.java:29-42).
- RecurringTransactionExecutor re-reads under lock, confirms the row is still
  active and due, then creates the movement and updates state in REQUIRES_NEW
  (:66-97). It calls ServiceExpense.newExpense or ServiceIncome.newIncome with
  source=recurring and recurring=true (:156-184).
- ServiceExpense and ServiceIncome validate active accounts, wallet access,
  and balance; the expense service also evaluates budgets.
- The executor deactivates ONCE rows. Other types advance by their interval
  until the next date is after today. If ECS was down, it creates at most one
  recovery movement per tick; a row is disabled if the next date exceeds the
  inclusive end date (:186-225).
- Failures are recorded in a separate transaction, with the reason truncated
  to 150 characters; the row is disabled after three consecutive failures. A
  success resets the count and reason but keeps last_failure_at (:110-154).

## Decision

The Go worker uses the same due-row query, locks each recurrence with
SELECT ... FOR UPDATE, revalidates state/date, and runs the income or expense
use case in the same pgx.Tx. The movement, balance, in-app notifications,
budgets, and next date commit together. platform/timex reproduces
LocalDate.plusMonths/plusYears by clipping to month end.

On error, that transaction rolls back. Go then records failed_attempts,
last_failure_reason, and last_failure_at separately and pauses after the third
failure. Successful movement keeps last_failure_at, matching the monolith.

The locked row lets a process see the advanced date after waiting for another
worker. ShedLock coordinates Spring scheduler instances, not AWS Scheduler.
Keep the EventBridge schedule DISABLED while ECS can start RecurringScheduler.
At cutover, stop the ECS scheduler and wait for executions to finish before
enabling the AWS schedule.

## Risks and limits

- If two schedules run in parallel, row locking and revalidation prevent both
  from committing the same due row only when both use this protocol and
  database. A monolith version that skips the lock or revalidation could
  duplicate movements; production ECS state was not checked.
- The monolith records a failure after releasing the execution lock. Another
  worker may commit between rollback and failure recording, so the history may
  describe an execution that is no longer the latest. Go preserves this order.
- After recording a failure, Go sends the localized recurring email. SES
  failure is logged without undoing failure state. Live SES delivery is NOT
  VERIFIED; see [ADR-0010](0010-external-effects.md).
- Recurrence CRUD is not implemented. Q16 executes rows already persisted by
  the monolith.

## Verification

Unit tests cover ONCE, DAILY, WEEKLY, MONTHLY, YEARLY, month/year clipping,
overdue recovery, and the inclusive end date. Isolated PostgreSQL tests with
bflow_go_rw cover income/expense and balance, auto_generated/recurring flags,
date advancement, last_failure_at preservation, two-worker exclusion,
inactive accounts, and pausing after three failures. Production was not
accessed and the schedule was not enabled.

## Not verified

- Whether the Spring scheduler and shared locks are active in production ECS.
- Actual account, pending execution, and AWS schedule state; no remote services
  were queried.
- Live SES delivery of recurring emails.
