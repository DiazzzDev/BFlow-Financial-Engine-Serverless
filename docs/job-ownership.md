# Propiedad y coordinación de jobs

Este documento describe la propiedad en el código de este checkout; no representa el estado remoto de ECS, EventBridge ni producción.

| Job | Dueño serverless en este repo | Lock compartido | EventBridge |
|---|---|---|---|
| `recurringTransactions` | Lambda `bflow-recurring` | `recurringTransactions` | `bflow-recurring-transactions`, `DISABLED` por defecto |
| `idempotencyCleanup` | Lambda `bflow-maintenance` | `idempotencyCleanup` | `bflow-idempotency-cleanup`, `DISABLED` por defecto |
| `rateLimitBucketCleanup` | Monolito | `rateLimitBucketCleanup` al migrar | Sin schedule Go en este bloque |
| `accountHardDeletion` | Monolito | `accountHardDeletion` al migrar | Sin schedule Go en este bloque |
| `gmailOAuthStateCleanup` | Monolito | `gmailOAuthStateCleanup` al migrar | Sin schedule Go en este bloque |
| `gmailAutoSync` | Monolito | `gmailAutoSync` al migrar | Sin schedule Go en este bloque |
| `walletInvitationCleanup` | Monolito | `walletInvitationCleanup` al migrar | Sin schedule Go en este bloque |
| `storedFileCleanup` | Monolito | `storedFileCleanup` al migrar | Sin schedule Go en este bloque |
| `flagOverdueSubscriptions` | Monolito | `flagOverdueSubscriptions` al migrar | Sin schedule Go en este bloque |
| `sendRenewalReminders` | Monolito | `sendRenewalReminders` al migrar | Sin schedule Go en este bloque |
| `reconcilePendingSubscriptions` | Monolito | `reconcilePendingSubscriptions` al migrar | Sin schedule Go en este bloque |

Go y Spring usan la tabla `shedlock` de la misma base y los nombres de la columna `name` deben coincidir exactamente. El rol runtime `bflow_go_rw` necesita `SELECT, INSERT, UPDATE` en esa tabla para adquirir y liberar locks; `docs/sql/bflow_go_rw.sql` concede esos permisos solo sobre `shedlock`. El lock es protección adicional para evitar solapamiento; no cambia quién es el dueño ni reemplaza el corte explícito de una schedule del monolito.

Las schedules Terraform actuales están declaradas `DISABLED` en `terraform/recurring.tf` y `terraform/maintenance.tf`. Permanecen así hasta que el dueño habilite cada schedule después de parar el scheduler equivalente del monolito y verificar que sus ejecuciones terminaron. No habilitar una schedule solo porque ya existe el lock compartido.

Antes de migrar cualquiera de los nueve jobs que siguen en el monolito:

1. Mantener su nombre `@SchedulerLock` como nombre Go exacto.
2. Documentar filtros, orden, efectos externos, límites y comportamiento de error en una ADR.
3. Probar paridad con el monolito en el Docker aislado.
4. Separar el cambio de arquitectura y su commit de los cambios de comportamiento autorizados.
5. Habilitar EventBridge solo en el corte aprobado por el dueño.

Referencias: [ADR-0011](adr/0011-job-execution-model.md), [plan de cutover](cutover-plan.md) y [diseño futuro SQS](job-fanout-design.md).
