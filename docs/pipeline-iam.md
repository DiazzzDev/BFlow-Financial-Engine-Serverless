# CI/CD inputs and AWS permissions

This file describes the access required by the workflows in this repository.
It is a policy specification, not evidence that AWS roles are configured. The
AWS roles, their OIDC trust policies, and the production GitHub approvals have
not been verified against an AWS account.

## GitHub Environments

Create `staging-plan`, `staging`, `production-plan`, and `production`. Set these
environment variables in all four environments: `AWS_ACCOUNT_ID` (12 digits),
`AWS_REGION`, `TF_STATE_BUCKET`, and `TF_STATE_READY=true`. Set
`AWS_PLAN_ROLE_ARN` in the two `*-plan` environments and `AWS_APPLY_ROLE_ARN` in
the two apply environments. Plan environments also need the `TF_VARS_HCL`
secret. The plan preflight checks all required Terraform variables and sample
placeholders without printing their values. The apply preflight independently
checks its state handoff, role, account, and backend variables.

The plan role checks runtime references with `ssm:DescribeParameters` and
`secretsmanager:DescribeSecret`. It does not call `GetParameter` or
`GetSecretValue`; the preflight checks the SSM parameter type and Gmail OAuth
secret metadata without reading their values. Terraform then validates the
configuration and provider read permissions during `terraform plan`.

`database-migrations.yml` has a separate contract: environment variable
`MONOLITH_FLYWAY_DISABLED=true` and secrets `FLYWAY_URL`, `FLYWAY_USER`, and
`FLYWAY_PASSWORD`. Its preflight already requires TLS, rejects the Lambda
runtime database roles, and refuses transaction-pooler port 6543. Migration
credentials are not needed by Go, Terraform, or Semgrep CI. `SONAR_TOKEN` is
optional today; when absent, the workflow reports that Sonar was skipped.

## Monolith configuration handoff

`BFlow-Backend/src/main/resources/application.yml` has required settings that
are not GitHub Actions inputs: `COGNITO_ISSUER_URI`, `LOGO_URL`,
`AWS_REGION`, `AWS_SES_FROM_EMAIL`, `S3_BUCKET`, receipt OCR request/results
queue URLs, the OCR results topic ARN, `TEXTRACT_SNS_ROLE_ARN`,
`COGNITO_USER_POOL_ID`, `WOMPI_CLIENT_ID`, and `WOMPI_CLIENT_SECRET`. Keep the
monolith values in its own runtime secret/configuration store.

The datasource placeholders have local defaults, so Spring can start without
production values unless the release process checks them separately. Production
must override `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, and `DB_PASSWORD`, and
set `DB_SSL_MODE` to require TLS. The default `COGNITO_WEB_CLIENT_ID` and local
URLs are also not a production validation. Gmail credentials and Polar tokens
default to empty; those integrations need their real runtime secrets before
enabling the related behavior. Firebase is optional and disabled by default.

Before a cutover, the owner must reconcile the Cognito pool and audiences, email
sender/logo, storage and OCR resources, database endpoint/TLS/credentials, and
payment-provider settings with the serverless environment. The serverless
deploy validates the references it owns; it does not read the monolith's
runtime secret store.

The serverless Terraform inputs map to existing or explicitly managed runtime
references: Cognito pool/client IDs, the private receipt bucket, SES identity,
email URLs, SSM parameter names for database/Polar/FCM/SES settings, and the
existing Gmail OAuth secret ARN. Database passwords and provider tokens belong
in SSM SecureString or Secrets Manager, never in `TF_VARS_HCL`. The serverless
stack uses Polar; it does not consume Wompi credentials.

## OIDC trust

Use separate plan and apply roles for each environment. Trust the GitHub OIDC
provider `token.actions.githubusercontent.com`, audience `sts.amazonaws.com`,
and an exact subject such as
`repo:OWNER/REPO:environment:staging-plan` or
`repo:OWNER/REPO:environment:production`. Replace `OWNER/REPO` with the actual
repository. Do not trust a repository-wide wildcard subject. The deploy job
requests only `contents: read` and `id-token: write`; CI jobs do not receive
AWS credentials.

## Plan role actions

Scope S3 state access to the state bucket and `bflow-serverless/*` keys. The
plan role needs `s3:ListBucket` (restricted by `s3:prefix`), `s3:GetObject` for
the state objects, and `s3:GetObject`, `s3:PutObject`, and `s3:DeleteObject`
for the `.tflock` lock objects. Terraform's S3 lock file is written even by a
plan.

Scope provider reads to the BFlow resources where AWS supports resource-level
permissions. The current Terraform inventory needs these read actions:

| Service | Read actions |
| --- | --- |
| IAM | `iam:GetRole`, `iam:GetRolePolicy`, `iam:ListRolePolicies`, `iam:ListRoleTags` |
| Lambda | `lambda:GetFunction`, `lambda:GetFunctionConfiguration`, `lambda:GetPolicy`, `lambda:ListVersionsByFunction`, `lambda:ListTags`, `lambda:ListEventSourceMappings` |
| CloudWatch Logs / alarms | `logs:DescribeLogGroups`, `logs:ListTagsForResource`, `cloudwatch:DescribeAlarms`, `cloudwatch:ListTagsForResource` |
| API Gateway | `apigateway:GET` |
| SQS | `sqs:GetQueueAttributes`, `sqs:GetQueueUrl`, `sqs:ListQueueTags`, `sqs:ListQueues` |
| SNS | `sns:GetTopicAttributes`, `sns:GetSubscriptionAttributes`, `sns:ListSubscriptionsByTopic`, `sns:ListTagsForResource` |
| KMS | `kms:DescribeKey`, `kms:GetKeyPolicy`, `kms:ListAliases`, `kms:ListResourceTags` |
| EventBridge Scheduler | `scheduler:GetSchedule`, `scheduler:ListTagsForResource` |
| S3 / runtime references | `s3:GetBucketCORS`, `s3:GetBucketLocation`, `ssm:DescribeParameters`, `secretsmanager:DescribeSecret` |

AWS list/describe APIs that do not support resource ARNs require `Resource: "*"`;
keep that exception limited to those read actions. `sts:GetCallerIdentity` is
used after role assumption and does not need an allow statement.

## Apply role actions

The apply role needs the plan read actions plus mutation actions for the
Terraform resources in `terraform/`: IAM roles and inline policies, Lambda
functions/permissions/event source mappings, CloudWatch log groups and metric
alarms, API Gateway APIs/integrations/routes/stages, SQS queues and policies,
SNS topics/policies/subscriptions, KMS key/aliases, Scheduler schedules, and
the existing receipt bucket CORS configuration. Grant the matching create,
update, delete, tag, and read actions for those resource types. For example:

- IAM: `iam:CreateRole`, `iam:DeleteRole`, `iam:PutRolePolicy`,
  `iam:DeleteRolePolicy`, `iam:UpdateAssumeRolePolicy`, `iam:TagRole`,
  `iam:UntagRole`, and `iam:PassRole`.
- Lambda: `lambda:CreateFunction`, `lambda:UpdateFunctionCode`,
  `lambda:UpdateFunctionConfiguration`, `lambda:DeleteFunction`,
  `lambda:AddPermission`, `lambda:RemovePermission`,
  `lambda:CreateEventSourceMapping`, `lambda:UpdateEventSourceMapping`, and
  `lambda:DeleteEventSourceMapping`.
- Logs/alarms: `logs:CreateLogGroup`, `logs:DeleteLogGroup`,
  `logs:PutRetentionPolicy`, `logs:DeleteRetentionPolicy`,
  `cloudwatch:PutMetricAlarm`, and `cloudwatch:DeleteAlarms`.
- API Gateway: `apigateway:POST`, `apigateway:PUT`, `apigateway:PATCH`, and
  `apigateway:DELETE`.
- Queues/topics/schedules: SQS `CreateQueue`, `DeleteQueue`,
  `SetQueueAttributes`, `TagQueue`, and `UntagQueue`; SNS `CreateTopic`,
  `DeleteTopic`, `SetTopicAttributes`, `Subscribe`, `Unsubscribe`,
  `SetSubscriptionAttributes`, `TagResource`, and `UntagResource`; Scheduler
  `CreateSchedule`, `UpdateSchedule`, `DeleteSchedule`, `TagResource`, and
  `UntagResource`.
- KMS/S3: KMS `CreateKey`, `PutKeyPolicy`, `CreateAlias`, `UpdateAlias`,
  `DeleteAlias`, `ScheduleKeyDeletion`, `CancelKeyDeletion`, `TagResource`, and
  `UntagResource`; S3 `s3:PutBucketCORS` and `s3:DeleteBucketCORS` on the
  specific receipt bucket.

Scope IAM role and Lambda `PassRole` access to `bflow-*` roles/functions in the
selected account and region. Restrict `iam:PassRole` with
`iam:PassedToService` to `lambda.amazonaws.com`, `scheduler.amazonaws.com`, and
`textract.amazonaws.com`. Keep state access on the same environment-specific
key. Do not attach `AdministratorAccess` or allow one environment's role to
write another environment's state.

The action list is the reviewed Terraform resource inventory, not a successful
AWS authorization test. A staging plan must pass with the read role, and a
reviewed staging apply must pass with the apply role before production can be
considered. Production remains blocked on the owner's environment approval and
the verified state handoff; CI success alone is not production readiness.
