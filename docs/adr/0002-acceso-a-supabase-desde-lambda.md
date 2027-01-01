# ADR-0002: Supabase PostgreSQL access from Lambda

- **Status:** Accepted; Supabase connection details still need verification
- **Date:** 2026-12-14

## Context

The monolith and Lambdas share Supabase PostgreSQL. Flyway remains owned by the
monolith: Go does not run Flyway, define migrations, or change the schema. Go
writes may use only columns and tables already created by the monolith.

A Lambda can scale faster than the shared database connection limit. Each
execution environment has its own pgx pool; Lambdas do not share one global
pool.

## Decision

1. Use the Supabase transaction-mode pooler URL stored as an SSM Standard
   SecureString. The application receives the parameter name in an environment
   variable and reads it with ssm:GetParameter(WithDecryption=true) at startup.
   Keep the value only in that Lambda environment's memory. Rotation does not
   refresh warm environments; recycle them or deploy a new version. Terraform
   does not read or write secret values, so they are not stored in state.
2. Do not attach Lambdas to a VPC solely to reach public Supabase; avoid adding
   a NAT Gateway. Require TLS in the URL, for example sslmode=require.
3. Configure pgxpool with MinConns=0, MaxConns=1 per environment by default,
   close idle connections after one minute, and set a 30-minute maximum
   lifetime. Increase DB_POOL_MAX_CONNS only after checking limits and
   concurrency.
4. Use pgx.QueryExecModeSimpleProtocol, with no client-side prepared-statement
   cache. Do not change search_path, create types, or keep server-side prepared
   statements. Use explicit transactions where atomicity is required.
5. If reserved_concurrent_executions is set, the approximate upper bound for a
   function is reserved concurrency × DB_POOL_MAX_CONNS. Without a reservation,
   Lambda can scale to its service and account quotas. Agree on concurrency
   only after checking the pooler's actual capacity.

## Compatibility and unverified items

- **Verified locally only:** PgBouncer 1.24.0 with pool_mode=transaction and
  max_prepared_statements=0 accepted the repository's pgx simple-protocol
  transaction, parameterized SQL, and INSERT ... ON CONFLICT probe against a
  disposable PostgreSQL 16 container. This does not verify the project's
  Supabase pooler configuration or limits.
- **NOT VERIFIED:** project pooler host, port, URL format, and availability.
  Confirm them with the project connection string and a short-lived connection
  test from the target region.
- **NOT VERIFIED:** project pooler behavior with the pgx version and
  QueryExecModeSimpleProtocol, including BEGIN/COMMIT and INSERT ... ON
  CONFLICT. The generic behavior was checked locally; a controlled staging
  integration test must confirm that transactions do not leak across
  connections.
- **NOT VERIFIED:** maximum connections and Lambda/Supabase limits for the
  active plan. Check Database Settings/Pooler and increase concurrency
  gradually while watching connection errors.
- **NOT VERIFIED:** outbound access to the Supabase endpoint from the chosen
  region without additional networking. Confirm with a test Lambda outside a
  VPC.

Simple protocol avoids depending on server-side prepared statements in a
transaction pooler. It is not confirmed for this project until the tests above
pass.

## Consequences

- No fixed-cost network or database resources are added; each environment uses
  a minimal pool.
- Reserved concurrency can protect PostgreSQL but throttle webhooks. If used,
  Polar must retry 429 and 5xx responses.
- processed_payment_events and idempotency_keys belong to the Flyway-managed
  schema; Lambda only writes to them.
