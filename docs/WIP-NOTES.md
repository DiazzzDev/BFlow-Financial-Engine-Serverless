# WIP notes

## Q4b complete - Q6a next

Q4b added docs/deploy-reads.md with exact stage packaging/plan/apply commands, SSM parameter names only, both Cognito client checks requiring token_use=access, the GET cutover sequence, and per-route rollback guidance. tools/perf/measure-pooler-readonly.ps1 sets transaction read-only, checks that the role has no DML grants, and fixes pgbench concurrency at five. Its PowerShell syntax parses locally.

No AWS apply or production connection was performed. Cloudflare zone/route/worker configuration is absent from this checkout, so the mutation command, live canary mechanism, production origins, and rollback IDs remain NO VERIFICADO in the runbook.

Next: Q6a idempotency.Execute extraction with four behavior cases. Then Q8, Q9, Q10-Q13, Q15-Q16, and Q14, in the order recorded in docs/agent-brief.md. Polar and Q7 are deferred.