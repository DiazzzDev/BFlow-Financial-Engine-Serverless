# Propiedad y coordinación de jobs

Este documento describe la propiedad en el código de este checkout; no representa el estado remoto de ECS, EventBridge ni producción.

| Job | Dueño serverless en este repo | Lock compartido | EventBridge |
|---|---|---|---|
| `recurringTransactions` | Lambda `bflow-recurring` | `recurringTransactions` | `bflow-recurring-transactions`, `DISABLED` por defecto |
| `idempotencyCleanup` | Lambda `bflow-maintenance` | `idempotencyCleanup` | `bflow-idempotency-cleanup`, `DISABLED` por defecto |
| `rateLimitBucketCleanup` | Monolito hasta el corte; retiro propuesto | No se crea en Go | Sin schedule Go; API Gateway aplica throttling por ruta |
| `accountHardDeletion` | Monolito | `accountHardDeletion` al migrar | Sin schedule Go en este bloque |
| `gmailOAuthStateCleanup` | Monolito | `gmailOAuthStateCleanup` al migrar | Sin schedule Go en este bloque |
| `gmailAutoSync` | Monolito | `gmailAutoSync` al migrar | Sin schedule Go en este bloque |
| `walletInvitationCleanup` | Lambda `bflow-maintenance` | `walletInvitationCleanup` | `bflow-wallet-invitation-cleanup`, `DISABLED` por defecto |
| `storedFileCleanup` | Lambda `bflow-maintenance` | `storedFileCleanup` | `bflow-stored-file-cleanup`, `DISABLED` por defecto |
| `flagOverdueSubscriptions` | Lambda `bflow-subscriptions-jobs` | `flagOverdueSubscriptions` | `bflow-flag-overdue-subscriptions`, `DISABLED` por defecto |
| `sendRenewalReminders` | Lambda `bflow-subscriptions-jobs` + worker `bflow-subscription-reminders` | `sendRenewalReminders` en el productor | `bflow-send-renewal-reminders`, `DISABLED` por defecto; SQS FIFO, consumidor limitado a 5 |
| `reconcilePendingSubscriptions` | Lambda `bflow-subscriptions-jobs` | `reconcilePendingSubscriptions` | `bflow-reconcile-pending-subscriptions`, `DISABLED` por defecto |

Go y Spring usan la tabla `shedlock` de la misma base y los nombres de la columna `name` deben coincidir exactamente. El rol runtime `bflow_go_rw` necesita `SELECT, INSERT, UPDATE` en esa tabla para adquirir y liberar locks; `docs/sql/bflow_go_rw.sql` concede esos permisos solo sobre `shedlock`. El lock es protección adicional para evitar solapamiento; no cambia quién es el dueño ni reemplaza el corte explícito de una schedule del monolito. `storedFileCleanup` solo selecciona archivos vencidos sin referencias a gastos, ingresos o `receipt_uploads`; la eliminación de cada archivo deja un `audit_records` con correlación por ID.

Las schedules Terraform actuales están declaradas `DISABLED` en `terraform/recurring.tf`, `terraform/maintenance.tf` y `terraform/subscriptions.tf`. Permanecen así hasta que el dueño habilite cada schedule después de parar el scheduler equivalente del monolito y verificar que sus ejecuciones terminaron. No habilitar una schedule solo porque ya existe el lock compartido.

Antes de migrar cualquiera de los jobs o consumidores que siguen en el monolito:

1. Mantener su nombre `@SchedulerLock` como nombre Go exacto.
2. Documentar filtros, orden, efectos externos, límites y comportamiento de error en una ADR.
3. Probar paridad con el monolito en el Docker aislado.
4. Separar el cambio de arquitectura y su commit de los cambios de comportamiento autorizados.
5. Habilitar EventBridge solo en el corte aprobado por el dueño.

`rateLimitBucketCleanup` se mantiene en el monolito hasta cortar ECS; su retiro al corte es una propuesta porque API Gateway aplica cuotas agregadas por ruta, no cuotas por usuario. No se crea schedule Go para ese mapa en memoria. Quedan pendientes `accountHardDeletion`, `gmailOAuthStateCleanup`, `gmailAutoSync` y el consumidor `gmailImport`; la primera se aborda en Q26 y Gmail en Q25.

Referencias: [ADR-0011](adr/0011-job-execution-model.md), [plan de cutover](cutover-plan.md), [ADR-0003](adr/0003-read-api-edge.md) y [diseño futuro SQS](job-fanout-design.md).
