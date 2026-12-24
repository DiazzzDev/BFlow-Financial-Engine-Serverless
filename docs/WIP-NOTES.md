# WIP notes

## Q8 complete - stopped before Q9

Q4b added docs/deploy-reads.md with exact stage packaging/plan/apply commands, SSM parameter names only, both Cognito client checks requiring token_use=access, the GET cutover sequence, and per-route rollback guidance. tools/perf/measure-pooler-readonly.ps1 sets transaction read-only, checks that the role has no DML grants, and fixes pgbench concurrency at five. Its PowerShell syntax parses locally.

No AWS apply or production connection was performed. Cloudflare zone/route/worker configuration is absent from this checkout, so the mutation command, live canary mechanism, production origins, and rollback IDs remain NO VERIFICADO in the runbook.

Q6a commit b92c6d6 split Middleware.Execute (9 lines) from the execution flow and PostgreSQL adapter. A table test covers first execution, identical replay, payload conflict, and an operation error. Checks passed with the cached Go 1.24 Docker image: gofmt -l . empty, go vet ./... exit 0, go test -count=1 ./... passed. The host session has no Go executable on PATH.

Q8 read the source at Platform/BFlow-Backend and added docs/alcance3-inventario.md, ADRs 0006/0007, and docs/alcance3-pendientes.md. The monolith ControllerCategory exposes POST and GET only; it has no update/delete service methods or routes, while Q10 requests create/update/delete. Per the behavior-parity barrier, Q9 and all writes are paused until this scope mismatch is resolved. No write harness or write endpoint was started.

Additional parity fact for the next run: monolith IdempotencyFilter saves the response after the service returns, while internal/idempotency.Execute includes the response row in the operation transaction. The ADR records the failure/concurrent-key cases as unresolved parity risk.
