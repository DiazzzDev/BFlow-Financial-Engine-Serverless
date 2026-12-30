# Plan de cutover: ECS monolito a serverless

**Estado:** plan preparado, no ejecutado. No detener ECS ni cambiar rutas con
este documento sin completar las puertas de salida. Toda acción de AWS,
Supabase, Cognito y Cloudflare corresponde al dueño.

## Puertas de salida antes de la ventana

El dueño confirma que el stage contiene el commit aprobado, los ZIP correctos,
los parámetros SSM necesarios como `SecureString`, el rol limitado de base de
datos y el authorizer con tokens `token_use=access` para web y mobile. Revisa
el plan completo de Terraform: el root también administra recursos de lectura
y la integración de suscripciones. Usa [deploy-reads.md](deploy-reads.md) y
[deploy-writes.md](deploy-writes.md) para comandos, nombres y pruebas. No
incluyas valores de secretos en comandos guardados ni en tickets.

Antes de detener ECS, el dueño resuelve los faltantes de
[migration-independence.md](migration-independence.md), que reemplaza los
conteos históricos de `inventory.md` como referencia de cobertura actual.
Cada endpoint/job retenido debe tener un destino probado en stage, incluidas
auth/usuarios, suscripciones, archivos, Gmail e imports. Legal, Contacto y OCR
tienen código serverless, pero requieren verificación real de sus integraciones.
Las pruebas de paridad son un proceso local separado y no forman parte de CI.
No declarar listo el corte hasta completar las barreras automáticas de calidad
y resolver las dependencias externas listadas en la matriz.

El agente prepara el commit SHA, confirma `gofmt -l .`, `go vet ./...`,
`go test -count=1 ./...`, la paridad local y `terraform validate`; entrega la
lista de rutas implementadas y los artefactos a construir. El agente no usa
credenciales de producción, no hace `terraform apply` y no modifica Cloudflare.

## Secuencia del corte

| Paso | Dueño | Agente |
|---|---|---|
| 1. Pausar cambios y deshabilitar los schedulers migrados del monolito. | Anuncia ventana de mantenimiento, detiene escrituras o aplica el modo de mantenimiento aprobado. Deshabilita `RecurringScheduler`, `IdempotencyCleanupTask`, `WalletInvitationCleanupTask`, `StoredFileCleanupTask`, `GmailAutoSyncScheduler`, `GmailOAuthStateCleanupTask` y los métodos `flagOverdueSubscriptions`, `sendRenewalReminders` y `reconcilePendingSubscriptions`; espera y confirma que sus ejecuciones y mensajes activos terminaron. Conserva `RateLimitCleanupTask` hasta apagar ECS. Para cuentas, ejecuta primero `bflow-account-hard-deletion` con `dryRun=true`, revisa IDs/filas/objetos y no habilites el borrado definitivo hasta aceptar el plan en stage. | Entrega cadencias y referencias de código; no cambia schedulers remotos. |
| 2. Detener ECS del monolito. | Después de comprobar que ningún endpoint que se conservará depende de ECS, escala el servicio ECS a cero y verifica cero tareas `RUNNING`, salud y drenaje de conexiones. Al detener ECS se retira también `RateLimitCleanupTask`; no hay schedule Go equivalente. API Gateway solo aporta un límite best-effort por ruta y no conserva cuotas independientes por usuario ni fallback por IP. No avanzar si una ruta pública todavía apunta a ECS. | Confirma qué controladores Go existen y cuáles están excluidos; no cambia el service ni la infraestructura real. |
| 3. Habilitar las schedules serverless. | Solo después de confirmar que ECS dejó de ejecutar esos jobs y que las ejecuciones en curso terminaron, el dueño habilita las schedules de `bflow-idempotency-cleanup`, `bflow-recurring-transactions`, `bflow-wallet-invitation-cleanup`, `bflow-stored-file-cleanup`, `bflow-account-hard-deletion`, `bflow-flag-overdue-subscriptions`, `bflow-send-renewal-reminders`, `bflow-reconcile-pending-subscriptions`, `bflow-gmail-auto-sync` y `bflow-gmail-oauth-state-cleanup` en la configuración Terraform de la cuenta objetivo. Para hard delete confirma primero el dry-run y los 30 días; verifica que `bflow_go_rw` tenga `SELECT, INSERT, UPDATE` en `shedlock`. Ejecuta `terraform validate`, revisa el plan completo y aplica el plan aprobado. Verifica estados con `aws scheduler list-schedules`/`get-schedule` y revisa invocaciones en CloudWatch. El lock `shedlock` compartido aporta exclusión adicional, pero no adelanta ni sustituye este corte. | Revisa la configuración y el plan que comparte el dueño. No ejecuta apply ni habilita schedules. Todas parten de `DISABLED`; cada job conserva el nombre de lock del monolito. Consulta [propiedad de jobs](job-ownership.md) y [ADR-0011](adr/0011-job-execution-model.md) para los locks compartidos. |
| 4. Enrutar lo que falta. | Cambia Cloudflare una ruta o grupo pequeño a la vez, con un canario y verificación por HTTPS después de cada cambio. Sigue el orden GET de [deploy-reads.md](deploy-reads.md) y el orden de escrituras categories → budgets → wallets → incomes → expenses → `POST /api/v1/tranfers` → recurring CRUD de [deploy-writes.md](deploy-writes.md). Conserva el origen anterior de cada regla. Las rutas excluidas de Go se mantienen en un destino que el dueño haya verificado o se retiran según la decisión del dueño; no las apuntes a una Lambda sin handler. | Compara el resultado del stage con la suite conocida y revisa logs que el dueño comparta sin secretos ni datos personales. No cambia reglas del tenant. |
| 5. Verificación posterior. | Prueba rutas con tokens temporales, confirma status/envelope, permisos, lecturas y escrituras canario, saldos antes/después, ausencia de duplicados de recurrencias, ejecución de la limpieza y errores en CloudWatch. Observa las métricas acordadas durante la ventana y firma la aceptación. | Diagnostica diferencias con los logs sanitizados y propone cambios para otra revisión; no hace reparaciones en producción. |

La schedule recurrente procesa una ocurrencia por fila y avanza la fecha en la
misma transacción que el movimiento. Aun así, conserva las evidencias de las
primeras ejecuciones y verifica saldos y fechas; ante cualquier movimiento
duplicado o saldo inesperado, detén promociones y aplica reversa.

## Reversa

**Fallo durante un canario antes de detener ECS:** el dueño devuelve solo la
regla Cloudflare afectada al origen anterior del monolito y repite la prueba
pública. Mantiene las demás rutas en su estado actual. No habilita el scheduler
monolítico mientras la schedule equivalente de AWS siga activa.

**Fallo después de detener ECS o habilitar schedules:**

1. El dueño cambia las schedules AWS de jobs migrados a `DISABLED`, revisa/aplica el plan y
   espera a que no haya invocaciones en curso. No habilita el scheduler del
   monolito todavía.
2. El dueño restaura la capacidad ECS aprobada, espera que la tarea pase health
   checks y prueba directamente el origen del monolito.
3. Si el rollback requiere devolver jobs, el dueño habilita los schedulers ECS
   afectados solo después de verificar que sus schedules AWS siguen `DISABLED`.
4. El dueño revierte únicamente las reglas Cloudflare necesarias al origen del
   monolito, siguiendo [deploy-reads.md](deploy-reads.md) y
   [deploy-writes.md](deploy-writes.md). Verifica cada ruta pública y conserva
   status, hora y request ID para investigar.
5. Si hubo una diferencia financiera, el dueño congela más escrituras y
   conserva filas, balances y logs para conciliación. No borra ni reejecuta
   movimientos como parte de la reversa.

## NO VERIFICADO

- Cuenta/región AWS objetivo, cluster y service ECS, tareas activas, control de
  mantenimiento, endpoints y estado real de las schedules.
- Reglas, precedencia, canario, origen y comando de cambio/reversa de
  Cloudflare. Este checkout no contiene configuración ni IDs de Cloudflare.
- Destino definitivo o retiro de endpoints fuera de Alcance 3 y de los
  schedulers excluidos en `docs/alcance3-pendientes.md`. Hasta que el dueño lo
  resuelva, el corte total de ECS no está listo.
- Parámetros SSM y recursos de stage, clientes Cognito, pruebas de producción,
  volumen del backlog recurrente, observación posterior y aceptación del
  dueño.
- El estado real de los locks y schedules en AWS/ECS no se verificó aquí. La prueba del contrato Go/ShedLock se ejecuta únicamente en el compose aislado y no autoriza el cambio de propietario en producción.
- `accountHardDeletion` se probó contra PostgreSQL desechable con fakes S3/Cognito; identidad real, cifrado/bucket, eliminación en Cognito, fallos externos y aceptación del dry-run siguen **NO VERIFICADO** en stage. `rateLimitBucketCleanup` no se transfiere: su retiro ocurre solo junto al apagado de ECS y se acepta la pérdida de cuota individual mientras la política de throttle por ruta siga pendiente de medición.
