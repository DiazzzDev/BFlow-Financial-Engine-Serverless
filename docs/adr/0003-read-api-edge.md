# ADR-0003: read API grouping and edge controls

- **Status:** Domain grouping accepted; rate-limit replacement awaits the owner.
- **Date:** 2026-12-16

## Domain grouping

Keep six Lambdas for the read API: dashboard, wallets, transactions, budgets,
categories, and notifications. The owner confirmed per-domain grouping, which
matches ADR-0001. Do not combine wallets with transactions or categories with
notifications: isolated IAM permissions, deployments, and concurrency are
more valuable than fewer artifacts, and idle Lambdas have no fixed compute
cost.

## API Gateway, Cognito, and throttling

- Use API Gateway HTTP API with its native Cognito JWT authorizer. Issuer and
  audience must match the monolith. API Gateway validates the token; Go consumes
  claims and does not validate or refresh the JWT. Configure the web and mobile
  app clients as audiences.
- The monolith's CognitoJwtConfig requires token_use=access. AWS documents that
  the HTTP API authorizer checks aud, or client_id when aud is absent; if both
  exist, it evaluates aud. It also checks issuer, signature, and expiration.
  AWS does not document validation of token_use, so Go must reject a claim
  other than access after gateway authorization.
- The monolith's AUTHENTICATED_API uses Bucket4j with capacity 100 and a greedy
  refill of 100 tokens every three minutes. Each monolith instance keeps its
  own bucket, keyed by user:<Cognito sub>; without a JWT it falls back to IP.
- Current Terraform proposes per-route throttles: GET at 0.555556 requests per
  second with burst 100; writes at 5 per second with burst 10. This ADR neither
  changes that configuration nor approves it as a replacement. API Gateway
  describes throttles as best-effort. They are shared per route, not per user,
  so they do not match the monolith bucket. The current configuration has not
  been tested in stage or approved.
- rateLimitBucketCleanup is retired when ECS stops; it is not migrated to Go.
  API Gateway HTTP API can throttle by stage or route, but users on one route
  share that best-effort quota. It does not preserve the monolith's 100 tokens
  per user for three minutes or its IP fallback. It may return 429, but does
  not restore per-user isolation. Measure the route policy in stage before
  treating it as verified. Do not create a Go schedule for this job.

### Replacement options to evaluate

| Option | Scope | Cost | Risk | Effort |
|---|---|---|---|---|
| Cloudflare by IP and route | Stops an IP at the edge before AWS; it does not represent the authenticated user in Bucket4j. | NOT VERIFIED: depends on the owner's plan, add-ons, number of rules, and zone. Cloudflare features vary by plan; inspect the actual account. | Users behind NAT may share limits; IPs can change; it does not preserve 100 tokens per user. | Low/medium if the plan supports the rules; test expressions, window, action, 429, and bypasses in stage. |
| API Gateway by route | Applies rate/burst targets per route key; the current values are in Terraform. | Standard request and transfer charges; confirm any throttle-specific marginal cost from the account configuration/bill. | Best-effort and shared by route; no per-user quota or monolith IP fallback. | Low: infrastructure exists; stage test and owner decision remain. |
| Per-user PostgreSQL counter | Atomic bucket/token state keyed by Cognito user ID, with IP fallback when there is no identity. | Adds reads/writes and shared database connections; measure capacity and cost. | Per-request load, hot rows per user, and API availability coupled to PostgreSQL. The monolith has no rate-limit table; this would require a new table without altering financial tables. | High: define refill/window, atomic SQL, expiry, IP fallback, migration, observability, and concurrency/load tests. |

Cloudflare documents rate-limiting rules and plan-dependent availability
([WAF feature matrix](https://developers.cloudflare.com/waf/),
[rate-limiting rules](https://developers.cloudflare.com/waf/rate-limiting-rules/)).
This does not confirm the zone's plan or rule quota. AWS describes HTTP API
throttling as best-effort and permits per-route settings
([HTTP API throttling](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-throttling.html)).
The owner must choose an option before changing configuration or stopping the
monolith job. Cloudflare plan inspection remains NOT VERIFIED.

Additional references: [API Gateway pricing](https://aws.amazon.com/api-gateway/pricing/)
and [HTTP API vs. REST API](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-vs-rest.html).
Distributed per-user throttling is deferred because it needs shared state or
another service and adds cost. Do not add caching: responses contain user
financial data, and the monolith has no equivalent caching policy.

## CORS, audit, and locale

- Match these CORS origins: http://localhost:5173, http://localhost:5174,
  http://127.0.0.1:5173, http://127.0.0.1:5174,
  https://bflow-2why.onrender.com, and https://www.bflow-studio.com. Enable
  credentials; allow GET, POST, PUT, PATCH, DELETE, and OPTIONS; allow
  Content-Type, Accept, Authorization, X-CSRF-TOKEN, and Idempotency-Key; expose
  Set-Cookie. This read API slice routes only GET.
- AuditFilter stores only POST/PUT/PATCH/DELETE events on mutable routes.
  Reads do not produce audit rows; do not add read auditing.
- LocaleConfig reads Accept-Language, supports English and Spanish, and falls
  back to Spanish. Success and domain-error messages should use the same
  negotiation. The current authentication entry-point message is hard-coded
  in English.

## Verification still needed

- No stage is deployed for this slice. Authorizer behavior, rejection
  responses, and CORS in API Gateway remain NOT VERIFIED in an invocation.
- Terraform creates Lambda logs and API Gateway access logs with seven-day
  retention. Actual ingestion, retention, and variable log costs have not been
  measured in AWS.
- NOT VERIFIED: whether JWTs from both app clients contain aud, client_id, or
  both, and whether Terraform audiences match the monolith. Test both access
  token types with the parity harness and stage authorizer. AWS documentation
  confirms aud/client_id selection in its
  [JWT authorizer guide](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-jwt-authorizer.html).
- The native API Gateway authorizer rejects requests before Lambda runs.
  Compare its status/body for invalid, expired, or JWKS-failure tokens with
  RestAuthenticationEntryPoint (401 envelope or 503) in stage. A Go handler
  cannot correct a response when it is not invoked.
- AWS describes HTTP API throttling as best-effort. Measure/confirm rate
  0.555556, burst 100, 429 behavior, and regional quota effects before routing
  traffic. HTTP API does not offer REST API's API-key client throttling; do not
  treat a per-route limit as an individual quota.
