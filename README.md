# BFlow Serverless

Independent Go/Terraform repository for the incremental BFlow backend migration. The existing Spring Boot service remains the Flyway owner and continues to share its Supabase PostgreSQL database.

## Current slices

`cmd/subscription-webhooks` receives Polar callbacks at both existing paths:

- `POST /api/v1/webhooks/polar`
- `POST /webhooks/polar`

It verifies Polar's signed raw body, rejects signatures older than five minutes, and deduplicates events in the existing `processed_payment_events` table. Successful callbacks retain the monolith's empty HTTP 200 response. Wompi is not implemented.

Alcance 2 adds six read-only API Gateway HTTP API domains: dashboard, wallets,
transactions, budgets, categories, and notifications. It does not add write
routes, custom DNS, Cloudflare routing, or changes to the Spring monolith.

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
named `bootstrap` at the archive root. The root Terraform module also manages
the existing subscription webhook, so build it alongside the six GET domains:

```powershell
$domains = @("dashboard", "wallets", "transactions", "budgets", "categories", "notifications", "subscription-webhooks")
foreach ($domain in $domains) {
    New-Item -ItemType Directory -Force ".\dist\$domain" | Out-Null
    docker run --rm -v "${PWD}:/src" -w /src golang:1.24 sh -c "CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/$domain/bootstrap ./cmd/$domain"
    Compress-Archive -Path ".\dist\$domain\bootstrap" -DestinationPath ".\dist\$domain.zip" -Force
}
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

GitHub Actions runs formatting, `go vet`, unit and Postgres integration tests, and `terraform validate`. When repository variable `AWS_ROLE_ARN` is configured, trusted runs assume it through GitHub OIDC; the trust policy must restrict `token.actions.githubusercontent.com` to this repository and intended branch/environment. Fork pull requests skip AWS authentication. The CI role needs no AWS resource permissions for these checks. The workflow does not deploy or mutate AWS resources.

The read-path parity job checks out `diazzzdev/BFlow-Backend`; configure the
repository secret `MONOLITH_REPO_TOKEN` with read access if the monolith
repository is private. Fork pull requests skip that checkout and parity job.

## Documentation

- [Refactor baseline and proposal](docs/refactor-baseline.md)
- [Refactor plan](docs/refactor-plan.md)
- [Refactor findings requiring approval](docs/refactor-findings.md)
- [Migration inventory](docs/inventory.md)
- [Layout and Lambda granularity ADR](docs/adr/0001-layout-y-granularidad.md)
- [Supabase/Postgres connection ADR](docs/adr/0002-acceso-a-supabase-desde-lambda.md)
- [Scopes 2–5 roadmap](docs/roadmap.md)
- [Money rounding ADR](docs/adr/0004-money-rounding.md)
- [Lambda concurrency proposal](docs/adr/0005-lambda-concurrency-proposal.md)

The local monolith checkout did not contain a checked-in OpenAPI document under `BFlow-Backend/docs/api`; route inventory is derived from controller annotations and must be reconciled with the authoritative OpenAPI document before later API modules are implemented.
