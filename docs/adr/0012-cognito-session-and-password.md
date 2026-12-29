# ADR-0012: Cognito session and federated password operations

- Status: accepted for the Authentication slice.

## Decision

Use the existing `github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider`
module through narrow Cognito session and password interfaces. The session
adapter uses `GetTokensFromRefreshToken` and `RevokeToken`; the existing admin
adapter uses `AdminGetUser` and `AdminSetUserPassword` for the signed-in user's
password operation. The user pool app client and current access token authorize
the session flow. Cognito documents that token operations use refresh tokens as
their authorization parameter, so the Lambda IAM policy grants only the two
admin operations on the configured user pool. See [Cognito API authorization
models](https://docs.aws.amazon.com/cognito/latest/developerguide/authentication-flows-public-server-side.html).

`POST /auth/session` requires the API authorizer's access-token subject and an
ID token for the same subject, then verifies the token pair returned by
Cognito. Restore returns existing access and ID tokens when they remain valid
for more than 30 seconds; otherwise it refreshes them. Logout always clears the
browser cookies even if token revocation fails. Restore and logout require an
exact allowed `Origin`. Cookie paths follow the accepted per-version prefix
contract in ADR-0009.

`POST /auth/password` accepts passwords of 8–256 UTF-16 code units. Cognito
admin calls are limited to users with `EXTERNAL_PROVIDER` status; other users
receive 403 and must use the current-password flow.

## Verification limits

Session and password behavior is covered with fakes. No live Cognito call,
deployed API Gateway authorizer, or AWS IAM policy was exercised; those remain
**NO VERIFICADO**. Terraform was validated locally only; never apply it as part
of this slice.
