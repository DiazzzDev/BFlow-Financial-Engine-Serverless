# Revisión del primer Terraform plan

Revisión estática de `terraform/` y de `Platform/BFlow-Backend/infra/terraform`
en el commit base `rc-1`. No se leyó state, no se hizo plan remoto ni apply.
Stage/AWS y la colisión real de nombres quedan **NO VERIFICADO**.

## Recursos que el plan inicial debería crear

Con un state serverless vacío, el plan puede mostrar recursos nuevos (`+`):

| Función | Recursos declarados |
| --- | --- |
| API HTTP, auth y rutas | `aws_apigatewayv2_api.read_api`, `aws_apigatewayv2_authorizer.cookie_or_bearer`, `aws_apigatewayv2_stage.read_api`, integrations/routes/permissions `public_api`, `read_api` y `write_api` para rutas v1/v2; Lambdas `authz`, `legal`, `contact`, `auth` y `subscription_webhooks`, la Function URL del webhook y sus log groups/IAM roles/policies. |
| Lecturas y escrituras | 11 `read_api` Lambdas: `dashboard`, `wallets`, `transactions`, `transfers`, `plans`, `budgets`, `categories`, `notifications`, `users`, `files`, `receipts`; 9 `write_api` Lambdas: `categories`, `budgets`, `wallets`, `incomes`, `expenses`, `transfers`, `recurring-crud`, `subscriptions`, `gmail`. Cada una agrega log group, IAM role/policy, integración y permisos de invocación. El API Gateway enruta v1/v2 al mismo handler. Q26 queda cerrado por `enable_account_lifecycle_routes=false`. |
| Jobs y schedules | Lambdas `maintenance`, `recurring`, `subscriptions-jobs`, `subscription-reminders`, `gmail-jobs`, `gmail-auto-sync` y `gmail-import`, con roles, policies, logs y mappings necesarios. Las 10 `aws_scheduler_schedule` son `idempotency_cleanup`, `wallet_invitation_cleanup`, `stored_file_cleanup`, `account_hard_deletion`, `recurring`, `gmail_auto_sync`, `gmail_oauth_state_cleanup`, `flag_overdue_subscriptions`, `send_renewal_reminders` y `reconcile_pending_subscriptions`; todas nacen `DISABLED`. |
| Mensajería y OCR | Colas y DLQs de receipt OCR, Gmail y recordatorios; tópico SNS de resultados OCR, suscripción SQS/SNS, policies y mappings; KMS key para el tópico OCR. El alias KMS de tokens Gmail es una consulta a un recurso existente. |
| Alertas y logs | Tópico SNS de alertas, policy, suscripción de email y cinco CloudWatch alarms, además de los grupos de logs de Lambdas y API Gateway. |
| Storage existente | `aws_s3_bucket_cors_configuration.receipt_uploads` apunta a `receipt_storage_bucket`. Terraform no crea ese bucket. Aunque el plan lo represente como `+` en este state, el apply escribe la configuración CORS del bucket existente. |

Para un state vacío, no se espera ninguna acción `~` de cambio ni `-` de
destrucción: el plan debe ser solo `+` más outputs. Si aparece cualquier cambio,
reemplazo o destrucción, cancelar y revisar el plan completo antes de aprobar.
La lista anterior no sustituye al plan real: `terraform validate` no comprueba
si existen esos nombres en AWS.

### Bloqueadores de colisión antes del apply

El monolito y serverless pueden apuntar a la misma cuenta/región. El monolito
declara con `project_name=bflow` las colas `bflow-receipt-ocr-requests`,
`bflow-receipt-ocr-requests-dlq`, `bflow-receipt-ocr-results`,
`bflow-receipt-ocr-results-dlq`, `bflow-gmail-imports` y
`bflow-gmail-imports-dlq`; serverless declara esos mismos nombres en
`terraform/receipt-ocr.tf` y `terraform/gmail.tf`. Hay atributos distintos en
colas OCR (por ejemplo visibility timeout y retención), por lo que no se debe
suponer que CreateQueue reutilizará los objetos existentes sin conflicto.
Compartirlas también dejaría dos states Terraform como dueños de la misma
infraestructura. El dueño debe resolver namespace/ownership y ver el plan AWS
antes del primer apply. No se renombraron recursos en este bloque.

El serverless requiere un bucket preexistente por `receipt_storage_bucket` y
administra su CORS. El monolito declara su bucket mediante
`aws_s3_bucket.files` (default HCL `bflow-files-dev`); la plantilla
`terraform.tfvars.example` usa un valor ficticio distinto. Confirma el bucket
real, propiedad, CORS actual y el dueño de su state. No aplicar CORS sobre un
bucket compartido sin comparar la configuración actual: la operación puede
reemplazar reglas existentes.

## Recursos con nombres que podrían coincidir

Comparación de literales/defaults en HCL; no es una consulta de AWS.

| Servicio | Monolito | Serverless | Evaluación |
| --- | --- | --- | --- |
| IAM roles | `bflow-ecs-task-execution-role`, `bflow-ecs-task-role`, `bflow-github-actions-role`, `bflow-textract-sns-publisher`, `bflow-dns-sync-lambda-role` | Roles `bflow-<dominio>-execution`, `bflow-<dominio>-write-execution`, `bflow-maintenance-execution`, `bflow-scheduler-invoke`, etc. | No se encontró una igualdad literal en HCL. Los nombres IAM son de cuenta; confirmar los nombres efectivos de variables antes del plan. |
| CloudWatch log groups | `/ecs/bflow`, `/aws/lambda/bflow-dns-sync` | `/aws/lambda/bflow-*`, `/aws/apigateway/bflow-read-api` | No se encontró igualdad literal en HCL. |
| SQS | Las seis colas OCR/Gmail listadas arriba | Mismos seis nombres; además colas nuevas `bflow-gmail-auto-sync*.fifo` y recordatorios | **Coincidencia directa; bloquear apply hasta resolver ownership/namespace.** |
| S3 | `aws_s3_bucket.files`, nombre definido por `s3_bucket_name` (default HCL `bflow-files-dev`) | No crea bucket; `aws_s3_bucket_cors_configuration.receipt_uploads` usa `receipt_storage_bucket` | Posible bucket compartido y escritura de CORS. Verificar antes del apply. |
| Dominios | Cloudflare DNS secret/worker; no se halló `aws_route53_record` ni custom domain de API Gateway en HCL monolito | API Gateway usa endpoint `execute-api`; no crea custom domain ni Route 53 | No hay colisión AWS literal en HCL. La ruta Cloudflare vive fuera de este Terraform y requiere coordinación del dueño. |
| Lambdas/API | Monolito declara `bflow-dns-sync`; usa ECS para la aplicación | Nombres `bflow-*` de serverless y API `bflow-read-api` | No se encontró una Lambda homónima para los handlers serverless en el HCL monolito revisado. |

`alias/bflow-gmail-refresh-tokens` se consulta con un data source en serverless;
no se crea ni se cambia. `gmail_oauth_secret_arn`, Cognito y la identidad SES
son referencias de entrada, no recursos nuevos de esos servicios.

## State y aislamiento del monolito

`terraform/backend.tf` de este repo declara `backend "s3" {}`. `deploy.yml`
configura bucket desde `TF_STATE_BUCKET`, key
`bflow-serverless/<target>.tfstate`, región, cifrado y `use_lockfile=true`.
Staging y production tienen keys distintas.

`BFlow-Backend/infra/terraform/versions.tf` no declara backend remoto: Terraform
usa el backend local por defecto en ese checkout. La inspección se limitó a
HCL; no se leyó `terraform.tfstate`, backups ni `*.tfvars` del monolito. El S3
backend/key de este repo no apunta al state local del monolito. Eso separa
states, pero no evita que dos states intenten crear o administrar un recurso
AWS con el mismo nombre; las colas anteriores y el bucket requieren resolución
explícita.

Los nombres AWS del stack serverless tampoco incluyen un sufijo de ambiente.
Si staging y production usan la misma cuenta y región, las keys separadas no
evitan choques entre sí en funciones, roles, log groups, queues y schedules.
Confirma separación de cuentas/regiones o un esquema de nombres por ambiente
antes de planear ambos targets.

## Inputs antes del plan/apply

El workflow toma `TF_VARS_HCL` del GitHub Environment `staging-plan`; no carga
`.env` ni `terraform.tfvars.example`. `check_deploy_config.py` no imprime
valores. Estos 16 nombres no tienen defaults y son obligatorios incluso para
un primer stage de lectura:

```text
alert_email
aws_region
cognito_domain
cognito_mcp_client_id
cognito_mobile_client_id
cognito_redirect_uri
cognito_user_pool_id
cognito_web_client_id
database_url_parameter_name
email_frontend_url
email_logo_url
gmail_oauth_secret_arn
polar_secret_parameter_name
receipt_storage_bucket
ses_from_identity_arn
support_email
```

Las demás variables tienen defaults y no hace falta asignarlas en
`TF_VARS_HCL` para un primer stage. Los nombres configurables son:

```text
authz_lambda_zip_path
db_pool_max_conns
enable_account_hard_deletion
enable_account_lifecycle_routes
fcm_service_account_json_parameter_name
function_name
gmail_api_base_url
lambda_zip_path
maintenance_database_url_parameter_name
maintenance_lambda_zip_path
polar_access_token_parameter_name
polar_environment
polar_product_id_pro_monthly
polar_product_id_pro_yearly
public_lambda_zip_paths
read_api_stage_name
read_api_throttling_burst_limit
read_api_throttling_rate_limit
read_lambda_memory_size
read_lambda_zip_paths
receipt_ocr_request_lambda_zip_path
receipt_ocr_result_lambda_zip_path
receipt_upload_allowed_origins
recurring_database_url_parameter_name
recurring_lambda_zip_path
reserved_concurrent_executions
ses_from_email_parameter_name
session_allowed_origins
tags
write_api_throttling_burst_limit
write_api_throttling_rate_limit
write_database_url_parameter_names
write_lambda_zip_paths
```

Para el primer canary de lectura conserva
`enable_account_lifecycle_routes=false` y
`enable_account_hard_deletion=false`. Los defaults de throttling y concurrencia
se mantienen; no hay toggle de Terraform para quitar del stack todas las rutas
de escritura.

En `staging-plan` también se necesitan variables/secret de pipeline según
[`stage-configuration.md`](stage-configuration.md):
`AWS_ACCOUNT_ID`, `AWS_REGION`, `TF_STATE_BUCKET`, `TF_STATE_READY`,
`AWS_PLAN_ROLE_ARN` y el secret `TF_VARS_HCL`. En `staging` se necesitan
`AWS_ACCOUNT_ID`, `AWS_REGION`, `TF_STATE_BUCKET`, `TF_STATE_READY` y
`AWS_APPLY_ROLE_ARN`. Valores, ARNs concretos y secretos no se copian aquí.

### SSM y Secrets Manager, en el orden del preflight

Crear los Parameter Store objects antes del plan, con los nombres actuales de
los inputs/defaults. El workflow solo consulta metadata/tipos; no lee valores.

| Orden | Input o map key | Nombre actual | Tipo requerido | Solo lectura inicial |
| ---: | --- | --- | --- | --- |
| 1 | `database_url_parameter_name` | `/bflow/serverless/database-url` | `SecureString` | Necesario para invocar lecturas PostgreSQL. |
| 2 | `polar_secret_parameter_name` | `/bflow/serverless/polar-webhook-secret` | `SecureString` | No se usa en GET de planes, pero el preflight exige que exista. |
| 3 | `polar_access_token_parameter_name` | `/bflow/serverless/payments/polar-access-token` | `SecureString` | No se usa en GET de planes, pero el preflight exige que exista. |
| 4 | `ses_from_email_parameter_name` | `/bflow/serverless/notifications/ses-from-address` | `String` o `SecureString` | No se usa en GET de planes, pero el preflight exige que exista. |
| 5 | `fcm_service_account_json_parameter_name` | `/bflow/serverless/notifications/fcm-service-account-json` | `SecureString` | No se usa en GET de planes, pero el preflight exige que exista. |
| 6 | `recurring_database_url_parameter_name` | `/bflow/serverless/recurring/database-url` | `SecureString` | Schedule está `DISABLED`; metadata sigue obligatoria. |
| 7 | `maintenance_database_url_parameter_name` | `/bflow/serverless/maintenance/database-url` | `SecureString` | Schedules están `DISABLED`; metadata sigue obligatoria. |
| 8 | `write_database_url_parameter_names[categories]` | `/bflow/serverless/write/categories/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 9 | `write_database_url_parameter_names[budgets]` | `/bflow/serverless/write/budgets/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 10 | `write_database_url_parameter_names[wallets]` | `/bflow/serverless/write/wallets/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 11 | `write_database_url_parameter_names[incomes]` | `/bflow/serverless/write/incomes/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 12 | `write_database_url_parameter_names[expenses]` | `/bflow/serverless/write/expenses/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 13 | `write_database_url_parameter_names[transfers]` | `/bflow/serverless/write/transfers/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 14 | `write_database_url_parameter_names[recurring-crud]` | `/bflow/serverless/write/recurring-crud/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 15 | `write_database_url_parameter_names[subscriptions]` | `/bflow/serverless/write/subscriptions/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |
| 16 | `write_database_url_parameter_names[gmail]` | `/bflow/serverless/write/gmail/database-url` | `SecureString` | Runtime no requerido por el smoke; preflight lo exige. |

El preflight además exige que exista el secret de Secrets Manager referido por
`gmail_oauth_secret_arn`; no es un parámetro SSM. Los paths de la tabla son los
actuales defaults/ejemplo y pueden cambiarse en `TF_VARS_HCL`, pero entonces
crear los nuevos nombres y revisar IAM. **Ningún objeto SSM es opcional antes
del apply con el workflow actual**, aunque varios no se llamen en un canary de
solo lectura: `check_runtime_inputs.py` valida metadata para todos. Deben tener
valores de stage válidos antes de invocar sus Lambdas.

Por último, la configuración actual no es una infraestructura sin rutas de
escritura: despliega las rutas normales de escritura. Q26 permanece apagado
con `enable_account_lifecycle_routes=false` y
`enable_account_hard_deletion=false`, y los 10 schedules permanecen
`DISABLED`. Un canary “solo lecturas” describe las pruebas que se ejecutan,
no una garantía de que las rutas de escritura no estén desplegadas.
