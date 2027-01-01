# Production readiness

**Overall status: not verified in AWS or stage.** Handlers, local parity, and a
Terraform plan do not prove that the service can receive production traffic or
operate without ECS.

## Current sources

- [v2 endpoint map](v2-endpoint-map.json): implementation and recorded evidence
  for each route. [Parity exceptions](parity-exceptions.md) is read by the
  static consistency checker.
- [Job ownership](job-ownership.md): implementation, lock, and declared
  schedule state. EventBridge schedules start disabled.
- [Deployment pipeline](deployment-pipeline.md): links to the central
  BFlow-Infrastructure workflows for artifacts, Terraform state, environments,
  roles, and parameters.

## Release blockers

1. Verify Cognito, PostgreSQL/SSM, S3, SES, SNS/SQS, Textract, Polar, and Gmail
   in stage with synthetic data. Fakes and Docker parity do not prove live
   integration or delivery.
2. Complete the Flyway handoff and confirm database history/checksums and the
   migration principal. Migration and deployment are separate workflows; the
   owner must verify the migration before starting deployment.
3. Confirm state bootstrap/import, a plan without unwanted changes, OIDC roles,
   approvals, secrets, and alarms in the target account.
4. Verify public routes, jobs, canary, metrics, and rollback. Do not stop ECS
   until every retained route and job has a confirmed owner and cutover choice.

Deployment and stage preparation are described in
[deployment-pipeline.md](deployment-pipeline.md); database ownership is in
[database-migrations.md](database-migrations.md). Traffic, schedules, ECS
shutdown, and rollback are in the [cutover plan](cutover-plan.md). These
repositories contain no evidence that those actions have been completed in
production.
