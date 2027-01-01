# Write parity harness

`internal/parity` and `tools/parity` run the same request against the isolated
Spring Boot monolith database and the isolated Go database. The databases are
separate Compose services, each migrated by the monolith and loaded with the
same versioned fixture. Tests reset their case rows before and after each run,
compare HTTP status and canonical response envelopes, then compare the affected
database fields.

Run the harness from the repository root:

```powershell
docker info
docker compose -f tools/monolith-isolated/compose.yml --profile parity up --abort-on-container-exit parity-test
```

The first run may need Maven Central to populate the local monolith build cache.
All later Go module access is offline (`GOPROXY=off`). `bflow_go_rw` is created
only by `testdata/seed/00_roles.sql` inside the disposable Compose database. No
production URL or credentials are accepted by the harness.

The Compose test service runs `go test -count=1 -v ./...`. PostgreSQL
idempotency tests require `PARITY_WRITE_DATABASE_URL` and exercise key-save
rollback, single execution under concurrent replay, and the persisted key/hash/
TTL/status/body contract. Domain write cases live beside the harness under
`tools/parity`; `docs/v2-endpoint-map.json` is the route-level inventory and
`docs/job-ownership.md` tracks jobs. Old scope snapshots are not active status
sources. A slice remains unverified until its cases execute and pass in this
profile.
