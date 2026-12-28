# BFlow Serverless

Independent Go/Terraform repository for migrating the BFlow backend from ECS to AWS Lambda. The serverless codebase targets Go 1.26. Until the migration handoff is completed, the Spring Boot service remains the Flyway owner and both backends share the Supabase PostgreSQL database.

## Current slices

`cmd/subscription-webhooks` receives Polar callbacks at both existing paths:

- `POST /api/v1/webhooks/polar`
- `POST /webhooks/polar`

It verifies Polar's signed raw body, rejects signatures older than five minutes, and deduplicates events in the existing `processed_payment_events` table. Successful callbacks retain the monolith's empty HTTP 200 response. Wompi is not implemented.

The API Gateway HTTP API has seven read and user Lambda domains (dashboard, wallets,
transactions, budgets, categories, notifications, users), six write domains, and
public Legal, Contact, and Cognito session routes. `GET /api/v1/legal/{documentType}`
serves the monolith's privacy, terms, and cookies documents in English or
Spanish. `POST /api/v1/contact` validates the monolith's request fields and
sends its contact template through SES, returning an empty HTTP 202. The
`authz` Lambda authorizer validates Cognito RS256 tokens from the `HttpOnly`
web session cookies or a Bearer header for mobile/MCP. Auth session routes
exchange PKCE codes, refresh through Cognito, and revoke the refresh token;
they return cookies only. The users Lambda synchronizes Cognito claims into
Postgres, idempotently bootstraps the Personal wallet and FREE subscription,
and serves `GET/PATCH /api/v1/users/me`. Profile picture and export routes
remain pending, as does the frontend migration to cookie-only requests.

The repository also has recurring and idempotency maintenance workers and the
receipt OCR request/result pipeline. EventBridge schedules remain disabled
until cutover. Gmail import, CSV import, subscription lifecycle APIs and
account deletion are not complete. See the [independence gap](docs/migration-independence.md)
for module-level status and operational blockers. Shared Supabase remains under
the monolith's Flyway migrations until the documented handoff.

## Local checks without installing Go

Start the isolated Postgres test database and run unit plus integration tests in the Go container:

```powershell
docker compose up -d postgres
docker compose run --rm test
docker compose down
```

Run vet in the same container:

```powershell
docker compose run --rm test go vet ./...
```

The integration test only connects to a local database named `bflow_test`. It creates and drops a temporary schema; it does not run or modify Flyway migrations.

## Build Lambda archives

Each function must be built for Linux ARM64 and packaged with an executable
named `bootstrap` at the archive root. Terraform manages the read and write
functions, Legal, Contact, Auth session, the Cognito authorizer, the
subscription webhook, and scheduled workers.
Build the deployable archives with:

```powershell
docker compose run --rm test bash scripts/build-lambdas.sh
```

Terraform uses `terraform/` as its working directory. Before planning, create
SSM **Standard SecureString** parameters outside Terraform:

- `/bflow/serverless/database-url`: Supabase pooler connection URL.
- `/bflow/serverless/polar-webhook-secret`: Polar webhook signing secret.

Copy `terraform\terraform.tfvars.example` to `terraform\terraform.tfvars`.
Set the AWS region, real parameter names, Cognito user-pool ID, and the same web
and mobile app-client audiences configured in the monolith. Do not put secret
values in Terraform variables, GitHub variables, or this repository. The
read API uses the default `execute-api` hostname and a stage named `read`;
there are no custom domains or DNS resources.

The read API starts at 256 MiB with one pgx connection per Lambda environment.
These are unmeasured starting settings. Per-route throttling is the PROPUESTO
token-bucket policy in ADR-0003 and must be approved/tested before production.

```powershell
terraform -chdir=terraform init
terraform -chdir=terraform validate
terraform -chdir=terraform plan
```

The public Function URL is the Polar callback; append `/api/v1/webhooks/polar` when configuring the endpoint in Polar.

## Alcance 2 validation and performance

The disposable Compose harness compares all 20 GET routes with the monolith:

```powershell
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated --profile parity run --rm parity-test
```

It requires the sibling `BFlow-Backend` checkout described in
[`docs/parity-harness.md`](docs/parity-harness.md). The fixture SQL is loaded
automatically after Flyway. Stage load/cold-start instructions and the
unmeasured-results status are in [`docs/perf-read.md`](docs/perf-read.md).
Per-endpoint JPA/SQL semantics are recorded in
[`docs/read-api-query-parity.md`](docs/read-api-query-parity.md).

## CI / OIDC

GitHub Actions separates CI, CodeQL, security scans, database migrations, architecture publication, and infrastructure deployment. Pull requests and pushes run internal Go quality, PostgreSQL integration, Terraform validation, migration grant checks, Lambda packaging, and secret/dependency/configuration scans. CI does not check out the monolith or run parity tests, and these checks do not assume AWS credentials.

The manual `Deploy infrastructure` workflow is restricted to `main`. It creates a saved Terraform plan against a per-environment S3 state key; applying that plan requires the matching GitHub Environment approval. Configure `staging-plan`, `staging`, `production-plan`, and `production` as described in [`docs/deployment-pipeline.md`](docs/deployment-pipeline.md). OIDC roles must be scoped to this repository, environment, and `main`; the plan role is read-only and the apply role is the only role with resource mutation permissions.

## Documentation

- [Refactor baseline and proposal](docs/refactor-baseline.md)
- [Refactor plan](docs/refactor-plan.md)
- [Refactor findings requiring approval](docs/refactor-findings.md)
- [Migration inventory](docs/inventory.md)
- [Serverless architecture diagram](docs/architecture/index.html)
- [Serverless architecture publication and status](docs/architecture/README.md)
- [Infrastructure pipeline and production runbook](docs/deployment-pipeline.md)
- [Serverless independence gap and remaining modules](docs/migration-independence.md)
- [Legal and Contact parity scope](docs/legal-contact-parity.md)
- [Layout and Lambda granularity ADR](docs/adr/0001-layout-y-granularidad.md)
- [Supabase/Postgres connection ADR](docs/adr/0002-acceso-a-supabase-desde-lambda.md)
- [Scopes 2–5 roadmap](docs/roadmap.md)
- [Money rounding ADR](docs/adr/0004-money-rounding.md)
- [Lambda concurrency proposal](docs/adr/0005-lambda-concurrency-proposal.md)

The local monolith checkout did not contain a checked-in OpenAPI document under `BFlow-Backend/docs/api`; route inventory is derived from controller annotations and must be reconciled with the authoritative OpenAPI document before later API modules are implemented.
