# Runbook único de salida a producción

**Estado: preparado, no ejecutado.** El dueño ejecuta estos pasos con el
environment y cuenta correctos. No copiar secretos a comandos, archivos, logs
ni este repo. No considerar gates de CI como prueba de AWS/stage.

## 1. Crear y proteger `main`

El dueño crea `main` desde el commit aprobado en GitHub y activa protección:
PR requerido, revisión del dueño, checks `CI / Required checks` y CodeQL, sin
force-push ni borrado. Este repo no crea ni empuja `main`.

- **Esperado:** la rama apunta al commit aprobado; cambios entran por PR.
- **Verificar:** abrir la configuración de reglas y confirmar checks, reviewer
  de producción y restricción a `main` según `deployment-pipeline.md`.
- **Reversa:** no integrar el PR si falta una regla; corregir protección antes
  de continuar.

## 2. Integrar solo después de los gates

```powershell
gh pr checks <pr-number> --watch
gh run list --branch main --limit 10
```

- **Esperado:** Go quality, integración PostgreSQL, Infrastructure/artifacts,
  security, migrations validation y CodeQL pasan para el SHA que se integrará.
- **Verificar:** `gh run view <run-id> --log-failed` no muestra jobs fallidos y
  `gh pr view <pr-number> --json mergeStateStatus` muestra `CLEAN`.
- **Reversa:** no mergear; reparar y volver a correr los checks sobre el mismo
  PR.

CI no usa roles AWS. El deploy comprueba inputs/metadata y construye el plan;
los roles plan/apply, permisos IAM, estado remoto, secretos runtime y acceso
real a proveedores siguen **NO VERIFICADO** hasta probarlos en stage.
Usa [`stage-configuration.md`](stage-configuration.md) como inventario para
configurar GitHub Environments; no se carga un `.env`.

## 3. Entregar migraciones a su dueño

Antes de aplicar una migración, confirma que ECS ya no ejecuta Flyway al
arrancar, que el historial y checksums reales fueron revisados y que el usuario
de migración es distinto de los roles Lambda. Para stage:

```powershell
gh workflow run database-migrations.yml --ref main -f target=staging -f change=<id>
gh run list --workflow database-migrations.yml --limit 5
```

- **Esperado:** validación PostgreSQL 16 y job `migrate` completan en el
  environment `staging`; la URL exige TLS y usa una conexión directa/session,
  no el transaction pooler.
- **Verificar:** summary de Actions y dueño de DB confirman versión/checksum
  aplicado; no imprimir `FLYWAY_URL` ni contraseña.
- **Reversa:** no revertir DDL a ciegas. Detener la promoción y seguir el plan
  de forward-fix del dueño de DB; mantener el monolito compatible con el
  esquema expandido.

Si no se completó el handoff, `MONOLITH_FLYWAY_DISABLED=true`, el principal de
migración y la aprobación del environment, detenerse aquí.

## 4. Plan y despliegue de stage

Primero verifica cuenta, estado importado, parámetros y recursos de stage. No
marques `TF_STATE_READY=true` hasta revisar importación y que el plan no recree
recursos existentes.

```powershell
gh workflow run deploy.yml --ref main -f target=staging -f change=<id>
gh run list --workflow "Deploy infrastructure" --limit 5
gh run view <run-id>
```

- **Esperado:** build arm64, plan guardado y apply del mismo artifact terminan
  bien en el environment staging; EventBridge sigue `DISABLED` y las rutas Q26
  siguen cerradas hasta su aprobación.
- **Verificar:** confirmar cuenta/region, resumen completo del plan y aprobación
  de stage; consultar Lambda, API Gateway, logs y parámetros solo por metadata.
- **Reversa:** si el plan es inesperado, cancelar antes de aprobar. Si ya se
  aplicó, crear un plan nuevo desde el commit conocido y revisarlo; no restaurar
  estado Terraform manualmente.

No pasar valores secretos por `TF_VARS_HCL`. Los roles plan/apply deben cumplir
`docs/pipeline-iam.md`; permisos efectivos y OIDC de las cuatro environments
siguen **NO VERIFICADO** hasta que el dueño vea el plan/apply de stage.

## 5. Probar integraciones que bloquean la promoción

Usa usuarios, mensajes y recursos sintéticos en stage. Detén promoción si falla
cualquier verificación.

| Dependencia | Comando/acción del dueño | Resultado esperado | Verificación | Reversa |
| --- | --- | --- | --- | --- |
| Cognito web, mobile y bflow-mcp | Seguir `docs/deploy-reads.md`; obtener un access token temporal por cada cliente. | Los tres clientes emiten tokens de acceso para la audiencia prevista. | Confirmar `token_use=access`, audience esperado y respuesta 200 en la ruta de prueba para cada token. | Mantener Cloudflare en el monolito y corregir el client o authorizer antes de repetir. |
| Token Gmail existente | En stage, descifrar un ciphertext sintético/cuenta de prueba con la clave KMS y encryption context del monolito; comparar resultado localmente, sin imprimirlo. | El token existente se descifra sin re-encriptar ni cambiar el formato guardado. | Comparar en memoria con el token sintético conocido; nunca imprimir ciphertext ni plaintext. | Mantener auto-sync y limpieza OAuth apagados y dejar Gmail en ECS. |
| SES | Ejecutar `aws sesv2 get-account` y `aws sesv2 get-email-identity --email-identity <identidad>`; enviar solo a un inbox controlado. | Cuenta fuera del sandbox, identidad verificada y correo recibido para los tipos/locales aplicables. | Confirmar estado de cuenta/identidad y recepción en el inbox controlado; revisar rebotes/quejas en métricas. El estado actual es **NO VERIFICADO**. | No habilitar notificaciones y mantener ECS como origen. |
| FCM | Registrar un dispositivo de prueba y enviar una notificación a un token desechable usando el secreto SSM configurado; no leer ni mostrar su valor. | El dispositivo de prueba recibe el push y un token inválido se desactiva. | Confirmar entrega en el dispositivo y el cambio de estado del token inválido en la DB. | Deshabilitar push y mantener la ruta en el monolito. |
| Polar | Ejecutar checkout/portal con producto de prueba; entregar webhook firmado y repetir el mismo evento. | El webhook válido aplica el cambio una vez y una redelivery no duplica pago/suscripción. | Comparar firma, estado final en DB, notificación e idempotencia del segundo delivery. | Mantener checkout/webhook en ECS y no habilitar jobs de suscripción. |
| Hard delete Q26 | Mantener la schedule apagada; con cuenta sintética, probar solicitud/cancelación y ejecutar el evento CloudWatch con `detail` (sin `dryRun`, que el handler interpreta como `true`): `aws lambda invoke --function-name bflow-maintenance --cli-binary-format raw-in-base64-out --payload '{"detail":{"job":"account-hard-deletion"}}' .\account-hard-deletion-dry-run.json`. | Lambda responde sin `FunctionError`; los logs muestran `account hard-deletion dry-run completed`; no se mutan DB, S3 ni Cognito. No ejecutar borrado real como parte de esta verificación. | Confirmar `ACCOUNT_HARD_DELETION_ENABLED=false`, revisar el log del dry-run y comparar snapshot DB/objetos antes y después. | Dejar las cinco rutas y schedule deshabilitadas; no cambiar el switch de emergencia. |

Las pruebas anteriores dependen de la configuración y credenciales reales del
dueño. Ninguna se considera hecha por el preview de email, fakes o CI.

## 6. Comparar v1 y v2 desde una máquina con acceso a stage

Configura URLs y token temporal solo en la sesión local. El programa hace GET,
solo lee `docs/v2-endpoint-map.json`, no imprime cuerpos/tokens y salta rutas
con `{param}` cuando no se entrega fixture.

```powershell
$env:COMPARE_V1_BASE_URL = "<monolith-stage-base-url>"
$env:COMPARE_V2_BASE_URL = "<serverless-stage-base-url>"
$env:COMPARE_ACCESS_TOKEN = "<short-lived-access-token>"
$env:COMPARE_ROUTE_FIXTURES_JSON = "<path-to-local-route-fixtures.json>"
go run ./tools/compare
Remove-Item Env:COMPARE_ACCESS_TOKEN
```

- **Esperado:** cero mismatches en las rutas comparadas; anotar el total
  skipped y agregar fixtures sintéticos antes de aceptar rutas con parámetros.
- **Verificar:** repetir manualmente respuestas de rutas críticas, owner checks,
  balances y errores con las pruebas stage de cada slice.
- **Reversa:** no cambiar origen de tráfico mientras haya mismatch; mantener
  monolito como origen y registrar la diferencia con su request ID sanitizado.

## 7. Preparar el cambio de dueño de jobs

Todas las schedules de Terraform nacen `DISABLED`. Antes de cambiar una:

1. El dueño pausa el job monolito correspondiente, espera su ejecución activa y
   comprueba que no dejó mensajes pendientes sin consumidor.
2. Confirma el mismo nombre de lock `shedlock` en `docs/job-ownership.md` y que
   los dos runtimes usan la misma base. El lock compartido es protección
   adicional y no reemplaza detener el dueño anterior.
3. Ejecuta el job Lambda en dry-run cuando exista y revisa el resultado.
4. Habilita solo la schedule aprobada mediante cambio Terraform, con plan
   guardado, aprobación y verificación de `aws scheduler get-schedule --name
   <nombre-de-schedule> --group-name default` y logs. Terraform omite
   `group_name`, así que estas schedules usan el grupo `default`.

**Esperado:** exactamente un scheduler dueño por job; la schedule AWS sigue
apagada hasta que se detuvo el job ECS equivalente. `rateLimitBucketCleanup` no
se migra: se retira junto con ECS; API Gateway no conserva la cuota personal de
Bucket4j. Para revertir, deshabilita primero EventBridge, verifica invocaciones
terminadas y luego devuelve el job al monolito.

## 8. Cambiar tráfico HTTP con una regla confirmada

El repo no contiene zona, reglas, IDs, origen público ni CLI de Cloudflare.
Antes del canario, el dueño identifica el control de routing real, exporta la
regla anterior y confirma cómo restaurarla. **NO VERIFICADO:** no hay un
comando mutador de Cloudflare que pueda documentarse con evidencia del repo.

- **Comando:** ejecutar el comando/flujo del tenant confirmado por el dueño;
  no inventar zone/route IDs.
- **Esperado:** promover una ruta o grupo pequeño al endpoint stage/serverless.
- **Verificar:** HTTPS público y URL stage con token temporal; revisar status,
  envelope, permisos y logs. Mantener el monolito listo durante el canario.
- **Reversa:** restaurar la regla exacta exportada, verificar la URL pública y
  no tocar otras rutas. No parar ECS si existe una ruta pública aún en ECS.

Avanza por los grupos en `docs/deploy-reads.md` y `docs/deploy-writes.md`.
Habilita por Terraform las rutas que el dueño aceptó; en particular, las cinco
rutas Q26 conservan `enable_account_lifecycle_routes=false` por defecto hasta
la prueba del usuario sintético y aprobación separada.

## 9. Apagar ECS al final

Registra cluster, servicio, desired count, configuración de scheduler, ruta
anterior y contactos on-call. Confirma que todas las rutas conservadas ya
apuntan al nuevo destino y que todos los jobs migrados tienen un solo dueño.
Este repo no crea los recursos ECS del monolito: `ECS_CLUSTER` y `ECS_SERVICE`
se obtienen del servicio activo en la cuenta AWS del dueño. Confirma primero el
cluster y servicio de la aplicación BFlow mediante `aws ecs list-clusters` y
`aws ecs list-services --cluster <cluster-arn>`; no uses nombres inferidos.
En PowerShell, asígnalos a `$env:ECS_CLUSTER` y `$env:ECS_SERVICE` desde esos
resultados y confirma el task definition antes de bajar el servicio.

```powershell
aws ecs update-service --cluster $env:ECS_CLUSTER --service $env:ECS_SERVICE --desired-count 0
aws ecs wait services-stable --cluster $env:ECS_CLUSTER --services $env:ECS_SERVICE
aws ecs describe-services --cluster $env:ECS_CLUSTER --services $env:ECS_SERVICE --query "services[0].{desired:desiredCount,running:runningCount,pending:pendingCount}"
```

- **Esperado:** `desired=0`, `running=0`, `pending=0`; CloudWatch no muestra
  jobs ni requests que sigan atendidos por ECS. La limpieza de rate-limit queda
  retirada con el scheduler del monolito.
- **Verificar:** probar cada ruta pública, comparar un read-only sample, revisar
  balances/idempotency, DLQs, locks, alarms y errores durante la ventana
  acordada.
- **Reversa:** si ECS debe volver, restaura el desired count guardado y espera
  health checks; devuelve primero las rutas afectadas al origen anterior.
  Antes de reactivar jobs monolito, confirma que la schedule serverless está
  `DISABLED` y sin invocaciones activas. No borrar ni reejecutar movimientos
  durante la reversa.

## Elementos todavía NO VERIFICADO

Roles/policies IAM y OIDC efectivos, estado/imports Terraform, secretos y
parámetros stage, descifrado de token Gmail existente con la clave KMS del
monolito, SES fuera del sandbox, FCM, Polar, los tres clients Cognito, reglas y
reversa Cloudflare, configuración pública, cluster/service ECS, schedules y
health checks reales. Solo el dueño puede realizar esas pruebas en AWS/stage.
