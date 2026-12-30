# Propiedad y coordinación de jobs

Este documento describe la propiedad en el código de este checkout; no representa el estado remoto de ECS, EventBridge ni producción.

| Job | Dueño serverless en este repo | Lock compartido | EventBridge |
|---|---|---|---|
| `recurringTransactions` | Lambda `bflow-recurring` | `recurringTransactions` | `bflow-recurring-transactions`, `DISABLED` por defecto |
| `idempotencyCleanup` | Lambda `bflow-maintenance` | `idempotencyCleanup` | `bflow-idempotency-cleanup`, `DISABLED` por defecto |
| `rateLimitBucketCleanup` | Monolito hasta apagar ECS; retirado en el corte | Sin lock Go | Sin schedule Go; API Gateway solo ofrece throttle best-effort compartido por ruta |
| `accountHardDeletion` | Lambda `bflow-maintenance` después del corte autorizado | `accountHardDeletion` | `bflow-account-hard-deletion`, `DISABLED` por defecto; dry-run disponible |
| `gmailOAuthStateCleanup` | Lambda `bflow-gmail-jobs` | `gmailOAuthStateCleanup` | `bflow-gmail-oauth-state-cleanup`, `DISABLED` por defecto |
| `gmailAutoSync` | Lambda `bflow-gmail-jobs` produce un mensaje por usuario; `bflow-gmail-auto-sync` consume FIFO | `gmailAutoSync` en el productor | `bflow-gmail-auto-sync`, `DISABLED` por defecto; concurrencia máxima 5 |
| `gmailImport` | Consumidor `bflow-gmail-import` de `bflow-gmail-imports` | No usa ShedLock; deduplica por fila `gmail_imports` y claim transaccional | SQS con DLQ y máximo de cinco recepciones |
| `receiptOcrRequest` | Lambda `bflow-receipt-ocr-request` | No usa ShedLock; SQS entrega y reintenta el mensaje | Event Source Mapping; AWS SQS/S3 **NO VERIFICADO** |
| `receiptOcrResult` | Lambda `bflow-receipt-ocr-result` | No usa ShedLock; idempotencia por estado del recibo | Event Source Mapping; AWS SNS/Textract/SQS **NO VERIFICADO** |
| `walletInvitationCleanup` | Lambda `bflow-maintenance` | `walletInvitationCleanup` | `bflow-wallet-invitation-cleanup`, `DISABLED` por defecto |
| `storedFileCleanup` | Lambda `bflow-maintenance` | `storedFileCleanup` | `bflow-stored-file-cleanup`, `DISABLED` por defecto |
| `flagOverdueSubscriptions` | Lambda `bflow-subscriptions-jobs` | `flagOverdueSubscriptions` | `bflow-flag-overdue-subscriptions`, `DISABLED` por defecto |
| `sendRenewalReminders` | Lambda `bflow-subscriptions-jobs` + worker `bflow-subscription-reminders` | `sendRenewalReminders` en el productor | `bflow-send-renewal-reminders`, `DISABLED` por defecto; SQS FIFO, consumidor limitado a 5 |
| `reconcilePendingSubscriptions` | Lambda `bflow-subscriptions-jobs` | `reconcilePendingSubscriptions` | `bflow-reconcile-pending-subscriptions`, `DISABLED` por defecto |

Go y Spring usan la tabla `shedlock` de la misma base y los nombres de la columna `name` deben coincidir exactamente. El rol runtime `bflow_go_rw` necesita `SELECT, INSERT, UPDATE` en esa tabla para adquirir y liberar locks; `docs/sql/bflow_go_rw.sql` concede esos permisos solo sobre `shedlock`. El lock es protección adicional para evitar solapamiento; no cambia quién es el dueño ni reemplaza el corte explícito de una schedule del monolito. `storedFileCleanup` solo selecciona archivos vencidos sin referencias a gastos, ingresos o `receipt_uploads`; la eliminación de cada archivo deja un `audit_records` con correlación por ID.

Las schedules Terraform actuales están declaradas `DISABLED` en `terraform/recurring.tf`, `terraform/maintenance.tf`, `terraform/subscriptions.tf` y `terraform/gmail.tf`. Permanecen así hasta que el dueño habilite cada schedule después de parar el scheduler equivalente del monolito y verificar que sus ejecuciones terminaron. Los consumidores SQS pueden existir antes; la schedule apagada no produce mensajes nuevos. No habilitar una schedule solo porque ya existe el lock compartido.

Antes de migrar cualquiera de los jobs o consumidores que siguen en el monolito:

1. Mantener su nombre `@SchedulerLock` como nombre Go exacto.
2. Documentar filtros, orden, efectos externos, límites y comportamiento de error en una ADR.
3. Probar paridad con el monolito en el Docker aislado.
4. Separar el cambio de arquitectura y su commit de los cambios de comportamiento autorizados.
5. Habilitar EventBridge solo en el corte aprobado por el dueño.

El fan-out de Gmail auto-sync implementa una clave persistente por ejecución/usuario/integración en `gmail_auto_sync_jobs` (V48 serverless-only), SQS FIFO con `MessageGroupId=user_id`, DLQ a cinco recepciones y concurrencia máxima 5. El consumidor mantiene el lookback de un día y máximo de 100 mensajes, y `gmail_imports` impide dos importaciones financieras para el mismo correo. El estado de Gmail y AWS sigue **NO VERIFICADO**.

`rateLimitBucketCleanup` permanece en el monolito hasta que ECS se apague y se retira en ese corte; no hay schedule equivalente en Go. El throttling de API Gateway limita por ruta con semántica best-effort y puede devolver 429, pero no asigna 100 tokens independientes por usuario cada tres minutos ni conserva el fallback por IP del monolito. Aceptar este cambio no habilita el corte ni reemplaza la verificación de stage. Q26 agrega el worker de borrado definitivo; su schedule también parte `DISABLED`, usa el lock compartido y ofrece `dryRun` para revisar los registros y objetos previstos. El lock `gmailAutoSync` protege al productor; la ejecución por usuario se deduplica con estado persistente y la unicidad de importación por correo.

Referencias: [ADR-0011](adr/0011-job-execution-model.md), [plan de cutover](cutover-plan.md), [ADR-0003](adr/0003-read-api-edge.md) y [diseño futuro SQS](job-fanout-design.md).
