# Configuración de stage

No hay un `.env` que el workflow de stage cargue. El despliegue obtiene la
configuración de GitHub Environments; Terraform entrega a cada Lambda nombres
de parámetros SSM/Secrets Manager, y los valores se guardan allí. Un `.env`
local no configura ni valida el stack de AWS.

El repo incluye `terraform/terraform.tfvars.example` como plantilla local de
variables Terraform, con valores ficticios. No es un `.env`, no contiene
credenciales utilizables y el workflow de GitHub no lo carga; el deploy usa el
secret `TF_VARS_HCL` del environment `*-plan`.

## Plantilla de GitHub Environments

Crear `staging-plan`, `staging`, `production-plan` y `production`. En cada uno:

```text
AWS_ACCOUNT_ID       = <cuenta AWS de 12 dígitos de ese environment>
AWS_REGION           = <región de ese environment>
TF_STATE_BUCKET      = <bucket de estado ya creado>
TF_STATE_READY       = false hasta que el dueño revise/importa el estado
```

Además, definir `AWS_PLAN_ROLE_ARN` como variable en `staging-plan` y
`production-plan`, `AWS_APPLY_ROLE_ARN` en `staging` y `production`, y el secret
`TF_VARS_HCL` en los dos environments de plan. El workflow de migraciones usa
separadamente `MONOLITH_FLYWAY_DISABLED` y los secrets `FLYWAY_URL`,
`FLYWAY_USER` y `FLYWAY_PASSWORD`. Las variables sensibles no se guardan en
este repo.

`TF_VARS_HCL` debe asignar estos inputs obligatorios de Terraform. El bloque es
un inventario de nombres, no un archivo ejecutable ni valores de ejemplo:

```hcl
# Completar en el secret TF_VARS_HCL del environment *-plan.
# aws_region = ...
# database_url_parameter_name = ...
# polar_secret_parameter_name = ...
# alert_email = ...
# cognito_user_pool_id = ...
# cognito_web_client_id = ...
# cognito_mobile_client_id = ...
# cognito_mcp_client_id = ...
# cognito_domain = ...
# cognito_redirect_uri = ...
# receipt_storage_bucket = ...
# ses_from_identity_arn = ...
# email_frontend_url = ...
# email_logo_url = ...
# support_email = ...
# gmail_oauth_secret_arn = ...
```

Conserva `enable_account_lifecycle_routes=false` y
`enable_account_hard_deletion=false` hasta que el dueño haya aprobado las
pruebas de stage. No pongas contraseñas, tokens, credenciales de correo ni
contenido de OAuth en `TF_VARS_HCL`: usa los parámetros SSM SecureString y el
secret de Gmail existentes. `docs/pipeline-iam.md` define los roles mínimos;
sus permisos efectivos todavía requieren un plan y apply aprobados en stage.

## Checklist de valores runtime

- Confirma los tres IDs de clientes Cognito y el URI de callback registrado.
- Crea/valida los nombres de parámetros SSM que usa Terraform y coloca en ellos
  las credenciales de DB, Polar, SES y FCM. Revisa el ARN de la clave KMS que
  cifra SecureString; no copies los valores a Actions.
- Confirma el bucket privado existente para recibos, su región y permisos S3.
- Confirma el ARN de identidad SES y que la cuenta pueda enviar fuera del
  sandbox antes de habilitar correo.
- Confirma el secret existente de OAuth Gmail y el alias KMS del monolito; la
  compatibilidad para descifrar tokens persistidos se comprueba en stage.
- Registra `TF_STATE_READY=true` solo después de preparar/importar el estado y
  revisar que el plan no recrea recursos existentes.

El preflight `scripts/check_deploy_config.py` verifica los inputs obligatorios
sin imprimir valores; `scripts/check_runtime_inputs.py` valida las referencias
AWS por metadata al crear el plan. Ambos dejan la existencia/acceso efectivos
NO VERIFICADO hasta ejecutarlos con los roles reales de stage.
