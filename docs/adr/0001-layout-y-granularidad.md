# ADR-0001: Go layout and Lambda granularity

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

BFlow is migrating in stages from a Spring Boot monolith to Go on AWS Lambda.
The services share a PostgreSQL database during coexistence. Idle cost should
approach zero, and infrastructure configuration should remain in Terraform.

## Decision

Use a Go monorepo with this layout:

```text
cmd/<domain-module>/       Lambda entry points, one per module
internal/<shared-capability>/ claims, responses, idempotency, DB, logging
terraform/                  original AWS configuration, now centralized
docs/                       current status, ADRs, and runbooks
```

The original Terraform configuration has moved to
[BFlow-Infrastructure](https://github.com/DiazzzDev/BFlow-Infrastructure/tree/main/stacks/serverless/production).
This repository keeps application code, its checks, and Lambda package builds.

Deploy one Lambda per domain module, not per endpoint. The first was
cmd/subscription-webhooks. Polar and future subscription webhooks may share a
process, deployment, IAM role, and operational limits only when doing so is
simple and safe. Keep provider-specific logic under internal/<provider>; do not
add a provider abstraction before more than one provider is implemented.

Use a public Lambda Function URL for subscription-webhooks: the provider calls
the server-to-server webhook and HMAC is its authentication, so a Cognito
authorizer does not apply. This avoids API Gateway per-request cost and an
always-on service. Accept only the paths already published by
PolarWebhookController. Migrated user APIs use API Gateway HTTP API with a
Cognito JWT authorizer. Go consumes validated claims and does not validate or
refresh tokens.

Public invocation is limited to the Function URL. The Lambda role is limited
to logs and the two configured SSM parameters; its log group retains logs for
seven days. The HMAC signature, age limit, and persistent deduplication remain
mandatory.

## Consequences

- subscription-webhooks is the first domain's deployment and concurrency
  boundary; no gateway or AWS database is added.
- Function URLs do not provide an authorizer or managed rate limit.
- Future functions preserve the monolith OpenAPI routes, bodies, response
  formats, and errors.
- Do not create one shared Lambda across domains or one Lambda per HTTP
  operation.
- The read API slice keeps six domain Lambdas: dashboard, wallets,
  transactions, budgets, categories, and notifications. The owner confirmed
  per-domain grouping on 2026-12-16. Proposed edge and throttling decisions
  are in [ADR-0003](0003-read-api-edge.md).

## Limitations

The local BFlow-Backend checkout has no OpenAPI file under docs/api. The Polar
route was checked against PolarWebhookController; other modules were inferred
from Java annotations rather than extracted from the contractual OpenAPI.
