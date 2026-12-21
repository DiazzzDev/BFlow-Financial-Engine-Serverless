# PgBouncer local compatibility check

This is a disposable local check only. It uses the repository's isolated Docker
Postgres database and synthetic `bflow_test` credentials. It does not connect to
Supabase or change the production TLS requirement in `internal/db`.

Run it with:

```powershell
docker compose --profile test run --rm test
```

The local pooler uses `pool_mode = transaction`, `max_prepared_statements = 0`,
and a five-connection server pool. The Go integration test uses pgx's
`QueryExecModeSimpleProtocol` and exercises parameterized SQL, `BEGIN`/`COMMIT`,
`INSERT ... ON CONFLICT`, and reads inside the transaction. The test removes
its unique probe row afterward; the probe table exists only in the isolated
local test database. These checks cover the protocol patterns the application
intends to use; they do not prove Supabase pooler compatibility, TLS
configuration, service limits, or behavior under production concurrency.

The image installs the PgBouncer package from Alpine 3.22 when built. The
validated build installed `pgbouncer-1.24.0-r0`; the package tag is not pinned
to a patch release.

## Status

- PgBouncer image/package build: passed; package version `1.24.0-r0`.
- Transaction pooling and pgx simple-protocol integration check: passed locally.
- Supabase connectivity, TLS, pool limits, and Lambda connection behavior: **NO VERIFICADO**.
- No stage deployment or Supabase connection is performed by this check.
