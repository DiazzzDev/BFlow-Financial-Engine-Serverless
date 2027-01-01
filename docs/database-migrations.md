# Database migration pipeline

The serverless repository contains an exact copy of the monolith's 46
historical Flyway migrations, V1 through V46, under `db/migrations/`, plus the
serverless-only V47 reminder fan-out table and runtime grants. V1–V46 were
copied without edits and their SHA-256 hashes matched. The monolith still has
Flyway enabled; do not run the production migration workflow until the
ownership handoff below is complete.

## Pipeline

`.github/workflows/database-migrations.yml` validates every migration change
on pull requests and pushes to `main` by applying the full chain twice to an
empty PostgreSQL 16 database. It checks `flyway_schema_history` validation,
locks, repeat execution, and runtime grants for tables introduced after V46,
including the `subscription_reminder_jobs` grants from V47.

Production is an explicit `workflow_dispatch` choice. The workflow selects the
matching GitHub Environment, so production approval comes from required
reviewers configured on the `production` Environment in repository settings.
The migration job fails closed unless the environment variable
`MONOLITH_FLYWAY_DISABLED=true` is set and the credentials use an account other
than `bflow_go_ro` or `bflow_go_rw`. The deployment operator runs this workflow
before starting a Lambda rollout. The repository currently has no Lambda
deployment workflow to connect as a dependent job; when that automation is
added, its deploy job must declare `needs: migrate` in the same release
workflow so a Lambda update cannot bypass the successful migration job.

## GitHub Environment configuration

Create `staging` and `production` Environments. Add required reviewers to
`production`, and set `MONOLITH_FLYWAY_DISABLED=true` only after the monolith
release has disabled Flyway at startup. Configure these Environment secrets:

| Secret | Value |
| --- | --- |
| `FLYWAY_URL` | JDBC URL for the database, using Supabase shared pooler session mode on port 5432, or a direct IPv6 URL if the runner/network supports it |
| `FLYWAY_USER` | The existing schema-owner migration user, separate from Lambda credentials |
| `FLYWAY_PASSWORD` | Password for the migration user |

GitHub-hosted runners are IPv4-only. Supabase direct database connections are
IPv6 unless the project has the IPv4 add-on; the shared session pooler is the
IPv4-compatible option. Flyway uses PostgreSQL JDBC through that session and
does not use transaction-mode pooling. The workflow rejects URLs on port 6543,
commonly used for transaction-mode pooling. Keep the credential in environment
secrets and do not print it in CI logs.

## Ownership handoff

1. Freeze database changes in the monolith and compare its migration folder to
   `db/migrations/`; V1–V46 must have identical names and bytes. V47 belongs
   only to serverless and must not be copied back to the monolith.
2. Release the monolith with Flyway disabled at startup. Do not add any later
   migration to the monolith after the handoff.
3. Confirm `flyway_schema_history` still records the same successful V1–V46
   checksums. Do not baseline or rename the history table.
4. Configure the session-pooler connection and the separate migration
   credential in the target GitHub Environment. Lambda roles continue using
   only `bflow_go_ro` and `bflow_go_rw`.
5. Set `MONOLITH_FLYWAY_DISABLED=true`, dispatch the workflow for staging,
   review its result, then dispatch production and approve through the
   production Environment. Start the Lambda rollout only after migration
   succeeds.

The current workflow guards the migration against premature use, but does not
change monolith configuration or provision the production migration account.
Those are handoff actions and must be completed before enabling production.

## Backward-compatible schema changes

Keep each migration compatible with the old and new Lambda versions. Use an
expand-and-contract sequence: add nullable columns/tables or compatible
indexes first; deploy code that can use them; remove or rename old structures
only in a later release after old Lambdas and rollback candidates no longer
depend on them. Each migration session sets `lock_timeout` to 5 seconds and
`statement_timeout` to 10 minutes to fail instead of holding a prolonged
production lock.

For a new table, grant runtime access in the same migration. The CI checker
requires `bflow_go_rw` table grants and either a `bflow_go_ro` table grant or
an `ALTER DEFAULT PRIVILEGES ... GRANT SELECT ON TABLES TO bflow_go_ro` in the
same migration. It starts after V46 so the historical migrations remain byte
identical. Review grants against the actual role matrix before merging.

## Release ordering

`.github/workflows/database-migrations.yml` and BFlow-Infrastructure's
`deploy-serverless.yml` are separate manual workflows; there is no job
dependency between them. The migration owner must verify the migration result
before the operator starts the Serverless deployment. The central workflow uses
the environment's S3 backend configuration and stops unless
`TF_STATE_READY=true`; that guard does not itself prove that state was imported
or that the plan is safe. Follow the [deployment pipeline](deployment-pipeline.md)
and verify the saved plan before approval. Keep schema changes compatible with
both old and new Lambda versions through the cutover.
