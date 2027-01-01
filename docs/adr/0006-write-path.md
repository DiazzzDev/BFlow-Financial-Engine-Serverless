# ADR-0006: transactions and locks for the write path

- **Status:** Accepted with an owner-approved atomicity difference.
- **Date:** 2026-12-24 (updated after Q8)

## Context

Financial mutations update wallets together with expenses, incomes, or
transfers. BFlow-Backend uses PESSIMISTIC_WRITE. When locking two wallets, it
orders their UUIDs with java.util.UUID.compareTo. WalletLockService,
RepositoryWallet.findByIdForUpdate, and ServiceTransfers.saveTransfer confirm
this behavior.

Go provides internal/platform/pg.WithTx and
internal/idempotency.Middleware.Execute. Execute supplies the business pgx.Tx
and saves the idempotent response in that same transaction.

## Decision

1. Run every multi-row mutation in a PostgreSQL transaction. Repositories
   receive pgx.Tx and execute the SQL.
2. Operations without idempotency use platform/pg.WithTx. Protected POST
   requests use idempotency.Middleware.Execute, which owns the transaction; do
   not nest another WithTx.
3. For wallet locks, validate access first, then lock each wallet once in the
   same signed UUID order as java.util.UUID.compareTo. Preserve source/destination
   roles even if lock order differs. Apply this to transfers, cross-wallet
   updates, and single-wallet create/delete/quick operations.
4. Reuse internal/idempotency for POST /api/v1/incomes and
   POST /api/v1/expenses. Do not add monolith-absent idempotency to categories,
   budgets, wallets, or PUT/PATCH/DELETE. Keep the misspelled transfer route
   /api/v1/tranfers and do not add audit behavior. By the separate Q13 decision,
   Go applies idempotency there only when Idempotency-Key is present. Without
   the header, keep behavior from parity commit abc67d1.
5. Before the operation, Go takes pg_advisory_xact_lock on a stable scope
   fingerprint so concurrent Go requests with the same key execute once.
   Advisory locks need no new table.
6. Match the BFlow-Backend idempotency_keys contract:
   - Header: Idempotency-Key. Reject null, empty, or whitespace-only values;
     otherwise store the value unchanged.
   - Unique identity: (idempotency_key, user_id, endpoint); endpoint is the
     requestURI path without the query string.
   - request_hash is lowercase hexadecimal SHA-256 of the raw request body.
   - TTL comes from app.idempotency.ttl and defaults to 24 hours.
   - Store only 2xx responses with status_code and UTF-8 response_body. Replay
     the same status and body. Java returns application/json; do not store
     response headers.
   - An expired row retains its unique key. The monolith executes the operation
     again but does not replace the expired row; Go must not upsert/renew it.
7. Create bflow_go_rw only in testdata/seed/00_roles.sql for the isolated local
   database. Never use this role in production, Supabase, deployment, or real
   API Gateway routes.

## Approved difference and canary risk

The owner approved committing the Go business write and idempotency key
together. In the monolith, the domain service commits before IdempotencyFilter
stores the key in a separate transaction. Results differ only if key storage
fails or concurrent requests use the same key; successful responses do not
change.

During a mixed canary, the monolith may commit a write but not yet insert the
key when Go checks the same (user, endpoint, key). If Go wins and the monolith
insert finishes later, the monolith may already have performed the business
effect; uniqueness can prevent a second key row but cannot undo that write. If
the monolith key wins while Go is saving, Go must roll back its write and
replay the stored status/body. The Q9 harness measures these races; the
monolith is not changed.

Go serializes requests with the same key/scope using pg_advisory_xact_lock.
ON CONFLICT DO NOTHING prevents renewal of an expired row. PostgreSQL tests
verify the exact opaque key, user/path/raw-body hash, 24-hour TTL, status/body,
rollback on insert failure, and one operation under concurrency.

### Q13 approved difference: keyed transfer idempotency

The monolith declares @RequestMapping("/api/v1/tranfers") in
../BFlow-Backend/src/main/java/bflow/tranfers/ControllerTransfer.java:34.
IdempotencyFilter.java:28-30,52-57 and AuditFilter.java:35-37,60-65 match the
prefix /api/v1/transfers instead. The typo leaves the controller route without
idempotency or audit; that controller has no /api/v1/transfers route. Q13
commit abc67d1 preserves this behavior. The owner separately approved Go
idempotency on /tranfers only when the header is present. Without it, preserve
status/body, writes, balance, and absence of audit/key from parity commit 1. Do
not create /api/v1/transfers.

With the header, preserve the contract verified in IdempotencyFilter.java,
IdempotencyService.java, IdempotencyProperties.java, and
IdempotencyRecord.java: opaque key, scope (key,user_id,requestURI path),
hexadecimal SHA-256 of the raw body, 24-hour TTL, 2xx only, and status/body
UTF-8 replay; no response headers. Go stores the transfer write and idempotency
row in one transaction under the approved atomicity difference above.

Canary risk: if the same keyed request reaches the monolith at /tranfers, the
monolith ignores the key and may repeat the movement; Go deduplicates it. The
shared table does not coordinate that request because the monolith neither
reads nor inserts the key on the misspelled route. Route keyed requests
consistently during the canary; do not change the monolith.

## Consequences

- A real failure to store the key also rolls back Go domain rows.
- Two simultaneous Go POSTs with the same scope invoke the operation once; the
  second receives the same status/body.
- Java-compatible UUID ordering prevents deadlocks with transfers still served
  by the monolith.
- Rollback and concurrency tests use isolated PostgreSQL, not mocks.
