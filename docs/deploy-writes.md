# Runbook del dueño: escrituras, stage y canario

Este runbook no se ejecutó contra AWS, Supabase ni Cloudflare. El agente no
ejecutó `terraform plan` ni `terraform apply`, no creó el rol remoto y no cambió
rutas públicas. Ejecuta primero en una cuenta y proyecto de stage aislados.

## 1. Crear el rol y aplicar los grants revisados

En Supabase, crea el rol de base de datos `bflow_go_rw` con `LOGIN`. Define su
contraseña directamente en el gestor de secretos aprobado; no la copies al
repositorio, Terraform, salida de terminal ni historial de comandos. Ejecuta
`docs/sql/bflow_go_rw.sql` como administrador de la base de stage. El SQL
revoca grants anteriores de ese rol en `public` y concede la matriz de rutas
Go, mantenimiento, recurrencias y los permisos mínimos `SELECT, INSERT, UPDATE` para
la tabla compartida `shedlock`, además de `DELETE` en `recurring_transactions`
para el CRUD. No contiene DDL ni permisos de secuencia.

```powershell
$env:BFLOW_STAGE_ADMIN_URL = "<URL-de-admin-de-stage-cargada-desde-el-gestor-aprobado>"
psql $env:BFLOW_STAGE_ADMIN_URL -v ON_ERROR_STOP=1 -f docs/sql/bflow_go_rw.sql
psql $env:BFLOW_STAGE_ADMIN_URL -v ON_ERROR_STOP=1 -c "SELECT grantee, table_name, privilege_type FROM information_schema.role_table_grants WHERE grantee = 'bflow_go_rw' AND table_schema = 'public' ORDER BY table_name, privilege_type"
Remove-Item Env:BFLOW_STAGE_ADMIN_URL
```

Compara la consulta con `docs/sql/bflow_go_rw.sql`. La conexión administrador
solo se usa para instalar y revisar grants. Las Lambdas se conectan con el rol
`bflow_go_rw`. Este repositorio no contiene la URL ni contraseña.

## 2. Crear los parámetros SSM

Crea cada parámetro como `SecureString`, con la clave KMS aprobada. Configura
el valor de cada URL con el usuario `bflow_go_rw` del stage. Terraform y este
runbook contienen únicamente los nombres:

| Lambda | Nombre SSM |
|---|---|
| categories-write | `/bflow/serverless/write/categories/database-url` |
| budgets-write | `/bflow/serverless/write/budgets/database-url` |
| wallets-write | `/bflow/serverless/write/wallets/database-url` |
| incomes-write | `/bflow/serverless/write/incomes/database-url` |
| expenses-write | `/bflow/serverless/write/expenses/database-url` |
| transfers-write | `/bflow/serverless/write/transfers/database-url` |
| recurring-crud | `/bflow/serverless/write/recurring-crud/database-url` |
| maintenance | `/bflow/serverless/maintenance/database-url` |
| recurring | `/bflow/serverless/recurring/database-url` |
| expenses-write y recurring | `/bflow/serverless/notifications/ses-from-address` |
| expenses-write y recurring | `/bflow/serverless/notifications/fcm-service-account-json` |

Comprueba solo que los once nombres existen; no leas los valores en pantalla:

```powershell
$parameterNames = @(
  "/bflow/serverless/write/categories/database-url",
  "/bflow/serverless/write/budgets/database-url",
  "/bflow/serverless/write/wallets/database-url",
  "/bflow/serverless/write/incomes/database-url",
  "/bflow/serverless/write/expenses/database-url",
  "/bflow/serverless/write/transfers/database-url",
  "/bflow/serverless/write/recurring-crud/database-url",
  "/bflow/serverless/maintenance/database-url",
  "/bflow/serverless/recurring/database-url",
  "/bflow/serverless/notifications/ses-from-address",
  "/bflow/serverless/notifications/fcm-service-account-json"
)
foreach ($name in $parameterNames) {
  aws ssm describe-parameters --parameter-filters "Key=Name,Option=Equals,Values=$name" --query "Parameters[].Name" --output text
}
```

## 3. Empaquetar y aplicar el stage

Desde PowerShell 7 en la raíz del repositorio, empaqueta cada comando de
escritura, mantenimiento y recurrencias. `terraform/` comparte el root module con lecturas y la
Lambda subscription-webhooks; revisa todo el plan, porque apply no se limita a
las escrituras.

```powershell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
New-Item -ItemType Directory -Force dist | Out-Null
$domains = @("categories-write", "budgets-write", "wallets-write", "incomes-write", "expenses-write", "transfers-write", "recurring-crud", "subscriptions-write", "subscriptions-jobs", "subscription-reminders", "subscription-webhooks", "maintenance", "recurring")
foreach ($domain in $domains) {
    $buildDir = Join-Path $env:TEMP ("bflow-lambda-" + $domain)
    New-Item -ItemType Directory -Force $buildDir | Out-Null
    go build -o (Join-Path $buildDir "bootstrap") ("./cmd/" + $domain)
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $domain" }
    Compress-Archive -LiteralPath (Join-Path $buildDir "bootstrap") -DestinationPath ("dist/" + $domain + ".zip") -Force
}

$env:AWS_PROFILE = "<perfil-aws-de-stage>"
aws sts get-caller-identity --query Account --output text
Copy-Item terraform/terraform.tfvars.example terraform/terraform.tfvars
```

Edita `terraform/terraform.tfvars` con los valores no secretos de la cuenta de
stage, los tres Cognito App Client IDs, el ARN de identidad SES y las URLs de
frontend/logo y soporte para las plantillas. Los nombres SSM de notificación
son los indicados arriba. No
incluyas URLs ni contraseñas de base de datos. Conserva el stage `read`: las
rutas nuevas se agregan al mismo HTTP API y stage.

```powershell
terraform -chdir=terraform init
terraform -chdir=terraform validate
terraform -chdir=terraform plan -var-file=terraform.tfvars -out=writes-stage.tfplan
terraform -chdir=terraform show -no-color writes-stage.tfplan
```

Confirma que `get-caller-identity` muestra la cuenta de stage y revisa cada
recurso, permiso de invocación y ruta del plan. Aplica solo el plan revisado:

```powershell
terraform -chdir=terraform apply writes-stage.tfplan
terraform -chdir=terraform output -raw read_api_base_url
terraform -chdir=terraform output -json write_api_lambda_names
```

Los límites de API Gateway para escrituras son una propuesta: 5 solicitudes
por segundo y burst 10 por ruta. Mídelos durante el canario antes de aceptarlos.
Las ocho Lambdas de escritura usan roles IAM separados; cada rol puede leer solo su parámetro
SSM y escribir logs en su propio grupo. No se configuró un límite de
concurrencia reservado.

La Lambda `bflow-maintenance` solo borra claves idempotentes con `expires_at`
menor que el corte actual, igual que el monolito. Su schedule de cada cuatro
horas se crea en estado `DISABLED`; no la habilites antes del corte final.

Las schedules de `bflow-flag-overdue-subscriptions`,
`bflow-send-renewal-reminders` y `bflow-reconcile-pending-subscriptions` se
declaran `DISABLED`. El consumidor `bflow-subscription-reminders` queda limitado
a cinco ejecuciones simultáneas; EventBridge no debe habilitarse hasta el corte
aprobado y después de parar el scheduler equivalente del monolito.

La Lambda `bflow-recurring` crea los movimientos debidos y avanza cada fila
bajo lock. Su schedule de cinco minutos también se crea `DISABLED`. No la
habilites mientras ECS ejecute `RecurringScheduler`; ambos procesos usan el
lock de fila para excluirse, pero el scheduler ECS mantiene un ShedLock propio
que no coordina el estado del schedule AWS. El runbook de corte final debe
deshabilitar primero el scheduler ECS y confirmar que no quedan ejecuciones en
curso.

## 4. Probar authorizer y canario

El HTTP API comparte el authorizer Cognito existente. Antes de enrutar tráfico,
obtén un access token temporal de cada cliente de stage y comprueba en local
que cada JWT tiene `token_use=access` y el `client_id` esperado. Sigue la
función `Test-ReadClient` de `docs/deploy-reads.md`, usando el base URL obtenido
arriba y un GET autenticado. No imprimas ni guardes los tokens.

Configura un usuario de prueba y datos canario propios de stage. Envía primero
la petición directamente al URL de stage y verifica status, cuerpo y filas
afectadas. Después cambia solo esa ruta pública a Go y repite la misma
petición por el hostname público. Mantén las demás rutas en el monolito. Para
cada ruta, registra su origen anterior y valida el request público antes de
promover la siguiente.

Orden de enrutado de escrituras, empezando por categorías y budgets:

1. `POST /api/v1/categories`.
2. `POST /api/v1/budgets`, `PATCH /api/v1/budgets/{id}`, `DELETE /api/v1/budgets/{id}`.
3. Wallets: `POST /api/v1/wallets`, `PATCH /api/v1/wallets/{id}`, `PUT /api/v1/wallets/{id}/opening-balance`, `PUT /api/v1/wallets/{id}/default`, `DELETE /api/v1/wallets/{id}`, `DELETE /api/v1/wallets/{walletId}/members/{memberId}`, `DELETE /api/v1/wallets/{walletId}/members/me`.
4. Incomes: `POST /api/v1/incomes`, `POST /api/v1/incomes/quick`, `PUT /api/v1/incomes/{id}`, `DELETE /api/v1/incomes/{id}`.
5. Expenses: `POST /api/v1/expenses`, `POST /api/v1/expenses/quick`, `PUT /api/v1/expenses/{id}`, `DELETE /api/v1/expenses/{id}`.
6. Transferencias: solo `POST /api/v1/tranfers` (con la errata del monolito).
7. Recurrencias CRUD: `GET /api/v1/recurring`, `GET /api/v1/recurring/{id}`,
   `GET /api/v1/recurring/wallet/{walletId}`, `POST /api/v1/recurring`,
   `PUT /api/v1/recurring/{id}`, `DELETE /api/v1/recurring/{id}` y los tres
   `PATCH /api/v1/recurring/{id}/{activate|deactivate|end-date}`. Este paquete
   no ejecuta movimientos; el worker sigue separado y su schedule está `DISABLED`.

La ruta de categories solo tiene POST. No agregues PUT, PATCH ni DELETE. No
enrutes `/api/v1/transfers`.

## 5. Reversión de una ruta

Si falla una ruta, restaura en Cloudflare el origen del monolito guardado para
esa misma expresión, publica el cambio y repite la petición pública con el
token temporal. Mantén las demás rutas en su estado actual. Orden de reversión
si se necesita volver todo el tráfico: recurring-crud, transfers, expenses,
incomes, wallets, budgets y categories. Confirma status/cuerpo del monolito
antes de continuar.

## NO VERIFICADO

- Cuenta y perfil AWS de stage, nombre de cuenta, User Pool, IDs de clientes,
  parámetros SSM reales, claves KMS, artefactos ZIP y plan/apply.
- Proyecto Supabase de stage, creación del rol remoto, contraseña, grants
  efectivos y compatibilidad del pooler con el límite de conexiones.
- Hostnames públicos y del monolito, mecanismo de Cloudflare, precedencia de
  reglas, soporte de canario, IDs de ruta, origen activo y comando exacto para
  cambiar o revertir una ruta. No hay Worker, zone ID ni configuración de
  Cloudflare en este checkout; no inventes valores ni ejecutes el cambio sin
  identificar la regla activa.
- Pruebas del authorizer real con clientes web/mobile, aceptación del header
  `Idempotency-Key`, comportamiento del canario y resultados de escrituras en
  stage.
