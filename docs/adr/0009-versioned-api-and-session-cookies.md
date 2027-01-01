# ADR-0009: API versions and session cookies

- **Status:** Accepted for Q18
- **Date:** 2026-12-24

## Decision

Version 1 and version 2 routes for an implemented operation reach the same
Lambda integration. platform/apigw converts /api/v2/ to the internal v1 key,
preserves the original path in Request.Path, and resolves POST
/api/v2/transfers to the historical POST /api/v1/tranfers key. The complete
operation and flag map is docs/v2-endpoint-map.json. Terraform registers both
prefixes for routes with handlers.

The /auth/session cookie Path follows the received version prefix:
/api/v1 or /api/v2. Request.SessionCookiePath implements this contract for the
session handler. Current Java config uses the fixed app.auth.session-cookie-path
setting (default /api/v1/auth/session) in
../BFlow-Backend/src/main/java/bflow/auth/services/CognitoSessionService.java:35
and applies it at :189-193. The per-request path is approved so v1 and v2
sessions can coexist during cutover. Go implements this in internal/session;
tests cover cookie issue and restore by prefix. Federated password operations
use Cognito authorization from the request.

The authorizer accepts the web, mobile, and bflow-mcp app clients. Terraform
gets their audiences from TF_VAR_cognito_web_client_id,
TF_VAR_cognito_mobile_client_id, and TF_VAR_cognito_mcp_client_id. Do not store
configuration values in this ADR.

## Consequences

- Existing clients may keep using v1 while each frontend flag enables its
  corresponding v2 route.
- Version 2 transfers use /api/v2/transfers; the v1 alias remains
  /api/v1/tranfers. Do not create /api/v1/transfers.
- The actual three app clients, AWS authorizer, and stage cookie behavior are
  NOT VERIFIED.
