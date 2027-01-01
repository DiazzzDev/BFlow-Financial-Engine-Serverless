# ADR-0007: write parity

- **Status:** Accepted and exercised in the isolated Q9 profile (2026-12-24)
- **Date:** 2026-12-24

## Decision

Run each case against two isolated PostgreSQL databases, one for the monolith
and one for Go. Reset both from the same versioned schema and seed before every
case. Send the same user identity, route, method, body, functional headers, and
Idempotency-Key to both services. Do not chain cases using data mutated by a
previous case.

The harness compares:

1. HTTP status and response envelope, followed by canonical JSON fields. Map
   generated UUIDs to created rows so relations and values can be compared
   without pretending random generators return identical UUIDs. Compare
   timestamps at the precision and timezone specified by the contract.
2. Rows created, updated, or deleted in the tables used by the case, including
   wallets (balance and initial value), wallet_users, budgets, expenses,
   incomes, transfer, recurring_transactions, notifications, audit_records,
   and idempotency_keys where applicable.
3. Validation errors, denied access, rollback, and idempotent replay: status,
   translated envelope, and exact row/balance presence or absence.

Select cases from existing methods and tests in Platform/BFlow-Backend, not
from Go handlers. Keep external effects disabled; compare writes to
notifications and audit_records. By owner decision, Q13 also includes
quick-income POST /api/v1/incomes/quick. It shares the incomes idempotency
prefix and uses the default OWNER wallet. Q12/Q13 concurrency tests also run
against the isolated local database and verify that crossed transfers finish
without deadlock and preserve the total balance.

## Isolation and operation

- The harness targets only isolated Compose services. Writes are limited to
  127.0.0.1:15432 or temporary internal Compose networks; it does not use
  BFLOW_POOLER_TEST_URL.
- Compose uses separate databases per implementation, temporary local
  credentials, and networks without production access. bflow_go_rw is seeded
  only in testdata/seed/00_roles.sql.
- Each reset reloads the same minimal fixture and does not reuse another
  test's state. Output records declared, executed, and passed cases. Any failure
  stops the slice without automatic repair.
- Run commands are in tools/parity/README.md. Q9 verified one replay with the
  monolith status/body and two PostgreSQL atomicity cases. Compare remaining
  endpoints by slice and mark them passed only after execution.
