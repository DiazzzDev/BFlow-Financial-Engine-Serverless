# Runbook del dueño: despliegue y canario de lecturas

Este runbook no se ejecutó contra AWS, Cognito, Cloudflare ni el pooler de
producción. Úsalo solo con una cuenta AWS de stage y credenciales temporales.
El root de Terraform tiene nombres fijos (bflow-read-api, bflow-dashboard,
etc.); el stage debe estar en una cuenta AWS separada de producción.

## Artefactos y stage de API Gateway

Desde PowerShell 7, en la raíz del repo, empaqueta los seis dominios de lectura
y la Lambda de suscripciones que comparte el root Terraform:

```powershell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
New-Item -ItemType Directory -Force dist | Out-Null
$domains = @("dashboard", "wallets", "transactions", "budgets", "categories", "notifications", "subscription-webhooks")
foreach ($domain in $domains) {
    $buildDir = Join-Path $env:TEMP ("bflow-lambda-" + $domain)
    New-Item -ItemType Directory -Force $buildDir | Out-Null
    go build -o (Join-Path $buildDir "bootstrap") ("./cmd/" + $domain)
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $domain" }
    Compress-Archive -LiteralPath (Join-Path $buildDir "bootstrap") -DestinationPath ("dist/" + $domain + ".zip") -Force
}
```

Usa el perfil AWS de stage. Confirma la cuenta antes de inicializar Terraform;
no ejecutes estos comandos con un perfil de producción:

```powershell
$env:AWS_PROFILE = "<perfil-aws-de-stage>"
aws sts get-caller-identity --query Account --output text
Copy-Item terraform/terraform.tfvars.example terraform/terraform.tfvars
```

El root Terraform no configura un backend remoto: el state queda local en el
checkout de stage. Mantenlo en un directorio protegido y no lo compartas ni
commitees. terraform.tfvars está ignorado por Git.

Edita terraform/terraform.tfvars con la región, el ID del User Pool, los dos
App Client IDs y los nombres SSM aprobados. No pegues valores de secretos en
ese archivo. Después ejecuta y revisa el plan:

```powershell
terraform -chdir=terraform init
terraform -chdir=terraform validate
terraform -chdir=terraform plan -var-file=terraform.tfvars -out=reads-stage.tfplan
terraform -chdir=terraform show -no-color reads-stage.tfplan
```

Comprueba que la cuenta de get-caller-identity es la cuenta de stage, que el
plan solo crea/modifica el stage esperado y que no elimina recursos antes de
aplicar el plan guardado:

```powershell
terraform -chdir=terraform apply reads-stage.tfplan
terraform -chdir=terraform output -raw read_api_base_url
terraform -chdir=terraform output -json read_api_lambda_names
terraform -chdir=terraform output -raw read_api_authorizer_id
```

read_api_base_url usa el stage Terraform read por defecto. El apply crea todo
el root module, incluida la Function URL de subscription-webhooks; no es un
apply exclusivo de API Gateway. No apliques si el plan incluye cambios ajenos
al stage.

## Parámetros SSM

Configura nombres de parámetros en Terraform, nunca valores:

| Propósito | Variable Terraform | Nombre de ejemplo del repo | Variable de entorno Lambda |
|---|---|---|---|
| URL read-only del pooler | database_url_parameter_name | /bflow/serverless/database-url | DATABASE_URL_PARAMETER_NAME |
| Secreto del webhook Polar (Lambda incluida en el mismo root) | polar_secret_parameter_name | /bflow/serverless/polar-webhook-secret | POLAR_WEBHOOK_SECRET_PARAMETER_NAME |

Los nombres de la tabla vienen de terraform/terraform.tfvars.example; el dueño
debe confirmar que existen en la cuenta/región de stage y que el parámetro de
base de datos contiene un rol read-only. Para comprobar solo nombres, sin
leer valores:

```powershell
aws ssm describe-parameters --parameter-filters "Key=Name,Option=Equals,Values=/bflow/serverless/database-url" --query "Parameters[].Name" --output text
aws ssm describe-parameters --parameter-filters "Key=Name,Option=Equals,Values=/bflow/serverless/polar-webhook-secret" --query "Parameters[].Name" --output text
```

**NO VERIFICADO:** nombres reales, existencia, política KMS, valores y rol de
base de datos configurado en la cuenta de stage/producción.

## Medición read-only del pooler

Con psql y pgbench instalados, carga BFLOW_POOLER_TEST_URL desde el gestor de
secretos aprobado en una sesión local protegida. No escribas la URL en el
repositorio, un archivo, historial de shell o log. El script fuerza TLS,
default_transaction_read_only=on, comprueba que el rol no sea elevado ni tenga
privilegios DML en tablas de usuario, y fija el benchmark en **5 clientes
máximo**:

```powershell
.	oolsperfmeasure-pooler-readonly.ps1 -DurationSeconds 60
Remove-Item Env:BFLOW_POOLER_TEST_URL
```

El benchmark ejecuta solo pgbench -S (SELECT), informa throughput/latencia de
pgbench y nunca hace pgbench -i. No aumentes los clientes. El script no se
ejecutó contra producción; el resultado y los límites del pooler siguen
**NO VERIFICADOS**.

## Authorizer Cognito

El authorizer Terraform acepta los App Clients web, mobile y bflow-mcp. El
pipeline entrega las audiences por las variables `TF_VAR_cognito_web_client_id`,
`TF_VAR_cognito_mobile_client_id` y `TF_VAR_cognito_mcp_client_id`. Obtén un
access token temporal por el flujo real de cada cliente en stage; no guardes
ni imprimas tokens. En una sesión PowerShell 7, define la URL de stage y los
datos sensibles solo desde el mecanismo local aprobado:

```powershell
$env:READ_API_BASE_URL = (terraform -chdir=terraform output -raw read_api_base_url)
$env:COGNITO_WEB_CLIENT_ID = "<web-app-client-id>"
$env:COGNITO_MOBILE_CLIENT_ID = "<mobile-app-client-id>"
$env:COGNITO_MCP_CLIENT_ID = "<bflow-mcp-app-client-id>"
$env:WEB_ACCESS_TOKEN = "<access-token-temporal-web>"
$env:MOBILE_ACCESS_TOKEN = "<access-token-temporal-mobile>"
$env:MCP_ACCESS_TOKEN = "<access-token-temporal-bflow-mcp>"
```

Decodifica el payload localmente y llama el endpoint autenticado con cada
token; el chequeo debe fallar si token_use no es access o si client_id no
coincide con ese cliente:

```powershell
function Test-ReadClient($Label, $Token, $ClientId) {
    $parts = $Token.Split(".")
    if ($parts.Length -ne 3) { throw "$Label token is not a JWT" }
    $payload = $parts[1].Replace("-", "+").Replace("_", "/")
    while (($payload.Length % 4) -ne 0) { $payload += "=" }
    $claims = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($payload)) | ConvertFrom-Json
    if ($claims.token_use -ne "access") { throw "$Label token_use is not access" }
    if ($claims.client_id -ne $ClientId) { throw "$Label client_id does not match" }
    $response = Invoke-WebRequest -Method Get -Uri ($env:READ_API_BASE_URL + "/api/v1/categories") -Headers @{ Authorization = "Bearer $Token" } -SkipHttpErrorCheck
    if ($response.StatusCode -ne 200) { throw "$Label authorizer returned HTTP $($response.StatusCode)" }
    Write-Output "$Label access token accepted"
}
Test-ReadClient "web" $env:WEB_ACCESS_TOKEN $env:COGNITO_WEB_CLIENT_ID
Test-ReadClient "mobile" $env:MOBILE_ACCESS_TOKEN $env:COGNITO_MOBILE_CLIENT_ID
Test-ReadClient "bflow-mcp" $env:MCP_ACCESS_TOKEN $env:COGNITO_MCP_CLIENT_ID
Remove-Item Env:WEB_ACCESS_TOKEN, Env:MOBILE_ACCESS_TOKEN, Env:MCP_ACCESS_TOKEN
```

Esto verifica los tres audiences y que la Lambda acepte token_use=access; no
prueba el rechazo del API Gateway nativo ante tokens expirados, firma inválida
o falla de JWKS.

**NO VERIFICADO:** User Pool, App Client IDs, issuer, flujos de login y forma
real de los tokens web/mobile no están disponibles en el repo. El authorizer,
los rechazos nativos, CORS y la conexión Lambda→Supabase requieren ejecución
en stage.

## Canario y orden de rutas GET en Cloudflare

El repo no contiene Worker, Origin Rule, route ID, zone ID ni origen productivo
de Cloudflare; Terraform crea un endpoint execute-api y no administra
Cloudflare. Por ello el cambio del origen y su porcentaje de canario son
**NO VERIFICADOS** aquí: no inventes IDs ni ejecutes cambios hasta que el dueño
identifique el mecanismo de ruteo ya activo.

Con ese mecanismo confirmado, enruta una ruta a la vez. Primero ejecuta una
solicitud de canario directa al stage, compara status y envelope con el
monolito, y deja el resto de rutas en el monolito. Promueve solo esa ruta;
revierte esa misma ruta al origen del monolito si hay diferencia. Sigue este
orden, de menor a mayor exposición de datos:

1. GET /api/v1/categories
2. GET /api/v1/notifications; GET /api/v1/notifications/unread-count
3. GET /api/v1/dashboard/balance; GET /api/v1/dashboard/averages;
   GET /api/v1/dashboard/recent-activity;
   GET /api/v1/dashboard/budgets-health
4. GET /api/v1/wallets; GET /api/v1/wallets/{id};
   GET /api/v1/wallets/{id}/info; GET /api/v1/wallets/{id}/expenses;
   GET /api/v1/wallets/{id}/incomes; GET /api/v1/wallets/{id}/members
5. GET /api/v1/transactions;
   GET /api/v1/wallets/{walletId}/transactions
6. GET /api/v1/budgets; GET /api/v1/budgets/{id}/detail;
   GET /api/v1/budgets/{id}/status;
   GET /api/v1/budgets/wallet/{walletId};
   GET /api/v1/budgets/wallet/{walletId}/summary

Antes y después de cada cambio, el dueño verifica por HTTPS la ruta pública y
la URL del stage. Ejemplo:

```powershell
Invoke-WebRequest -Method Get -Uri ($env:READ_API_BASE_URL + "/api/v1/categories") -Headers @{ Authorization = "Bearer $env:WEB_ACCESS_TOKEN" } -SkipHttpErrorCheck
Invoke-WebRequest -Method Get -Uri ($env:PUBLIC_API_BASE_URL + "/api/v1/categories") -Headers @{ Authorization = "Bearer $env:WEB_ACCESS_TOKEN" } -SkipHttpErrorCheck
```

Reversión por ruta: en el control Cloudflare confirmado, asigna de nuevo el
origen exacto del monolito a la misma expresión/ruta de la lista, publica la
regla y repite el Invoke-WebRequest contra PUBLIC_API_BASE_URL. No reviertas
otras rutas si solo falló una. Guarda antes de cada cambio la configuración
anterior de esa ruta.

**NO VERIFICADO:** hostname/API pública, hostname del monolito, motor de
ruteo Cloudflare, match precedence, canary/weighted routing de tráfico
productivo, regla activa por ruta y comando de rollback del tenant. No existe
evidencia en el repo para un comando mutador de Cloudflare ni para afirmar que
alguna ruta ya se enruta allí.
