# WIP notes

## Q10 complete - Q11 next

Q4b added docs/deploy-reads.md with exact stage packaging/plan/apply commands, SSM parameter names only, both Cognito client checks requiring token_use=access, the GET cutover sequence, and per-route rollback guidance. tools/perf/measure-pooler-readonly.ps1 sets transaction read-only, checks that the role has no DML grants, and fixes pgbench concurrency at five. Its PowerShell syntax parses locally.

No AWS apply or production connection was performed. Cloudflare zone/route/worker configuration is absent from this checkout, so the mutation command, live canary mechanism, production origins, and rollback IDs remain NO VERIFICADO in the runbook.

Q6a commit b92c6d6 split Middleware.Execute (9 lines) from the execution flow and PostgreSQL adapter. A table test covers first execution, identical replay, payload conflict, and an operation error. Checks passed with the cached Go 1.24 Docker image: gofmt -l . empty, go vet ./... exit 0, go test -count=1 ./... passed. The host session has no Go executable on PATH.

Q8 source inspection is complete and committed in e8cb4c4. The owner resolved categories to POST only (no Go-only update/delete), approved atomic Go idempotency with exact monolith key/scope/hash/TTL/status/body contract and required failure/concurrency tests, and added quick-income to Q13. The atomic adapter follow-up is now implemented; Q9 is next.

The authorized idempotency follow-up keeps the opaque key unchanged, scopes by key/user/path, hashes raw request bytes, preserves status/body and the 24-hour default, and does not replace expired unique rows. PostgreSQL integration tests cover key-save rollback, one operation for concurrent identical Go requests, replay, and persisted contract fields.

Q9's Compose profile now starts separate migrated/seeded monolith and Go databases. The Docker run passed the existing 32/32 read baseline, the real monolith-to-Go idempotency replay case (same status/body), and both PostgreSQL atomicity cases. The detailed runbook is `tools/parity/README.md`; Q10 is next.

Q10 implements only `POST /api/v1/categories` in `cmd/categories-write`; the existing categories Lambda retains only GET. It uses the monolith's `system_defined=false`, response status/message, enum validation, and field error key. Docker parity passed 3/3 cases (create and two validation cases); full gofmt, vet, and test suite are green. Q11 is next.

The code preserves the known monolith ordering difference: Go includes the response row in the operation transaction, while the monolith saves it after the service returns. The owner-approved failure/concurrency divergence and mixed-backend canary race remain recorded in ADR-0006.
