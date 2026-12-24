# ADR-0008: worker de transacciones recurrentes

- Estado: Aceptado para Q16; schedule AWS creado DISABLED.
- Fecha: 2026-12-24.

## Evidencia del monolito

- `../BFlow-Backend/src/main/java/bflow/recurring/services/RecurringScheduler.java:20-25` ejecuta cada cinco minutos y toma `@SchedulerLock(name = "recurringTransactions")`.
- `../BFlow-Backend/src/main/java/bflow/recurring/services/RecurringExecutionService.java:99-113` lista las filas debidas y aísla cada ejecución para continuar tras un fallo. `:122-150` guarda el fallo y luego intenta enviar un email.
- `../BFlow-Backend/src/main/java/bflow/recurring/RepositoryRecurringTransaction.java:29-42` selecciona `active=true`, `nextExecutionDate <= hoy` y `endDate IS NULL OR endDate >= hoy`; `findByIdForUpdate` usa `PESSIMISTIC_WRITE`.
- `../BFlow-Backend/src/main/java/bflow/recurring/services/RecurringTransactionExecutor.java:66-97` vuelve a leer bajo lock, confirma que sigue activa y debida, crea el movimiento y actualiza el estado dentro de `REQUIRES_NEW`. `:156-184` llama a `ServiceExpense.newExpense` o `ServiceIncome.newIncome` con `source=recurring` y `recurring=true`.
- `../BFlow-Backend/src/main/java/bflow/expenses/services/ServiceExpense.java:119-165` y `../BFlow-Backend/src/main/java/bflow/income/ServiceIncome.java:107-139` validan cuenta activa, acceso al wallet y balance; el servicio de gastos también evalúa presupuestos.
- `../BFlow-Backend/src/main/java/bflow/recurring/services/RecurringTransactionExecutor.java:186-225` desactiva ONCE; otros tipos avanzan por intervalo hasta que la fecha quede después de hoy. Si ECS estuvo caído, crea como máximo un movimiento de recuperación por tick. La recurrencia se desactiva si la siguiente fecha supera el fin inclusivo.
- `../BFlow-Backend/src/main/java/bflow/recurring/services/RecurringTransactionExecutor.java:110-154` registra los fallos en una transacción separada, trunca el motivo a 150 caracteres y desactiva al tercer fallo consecutivo. Un éxito reinicia el contador y el motivo, pero no borra `last_failure_at`.

## Decisión

El worker Go usa la misma consulta de vencimientos, bloquea la recurrencia con `SELECT ... FOR UPDATE`, revalida estado/fechas y ejecuta el caso de uso de ingreso o gasto usando el mismo `pgx.Tx`. El movimiento, balance, notificaciones in-app/budgets y avance de fecha confirman juntos. El siguiente día se calcula con `platform/timex` para reproducir `LocalDate.plusMonths/plusYears` con recorte al final del mes. Un error revierte esa transacción; después se registra por separado en `failed_attempts`, `last_failure_reason`, `last_failure_at` y se pausa al tercer fallo. Un movimiento exitoso conserva `last_failure_at`, como el monolito.

La fila con lock es el protocolo de exclusión que permite que un proceso vea la fecha ya avanzada después de esperar por otro. `ShedLock` solo coordina instancias del scheduler Spring y no coordina Scheduler de AWS. La schedule de EventBridge queda DISABLED; no se habilita mientras ECS pueda iniciar `RecurringScheduler`. El corte deshabilita el scheduler de ECS y espera el fin de sus ejecuciones antes de habilitar la schedule AWS.

## Riesgos y límites

- Si dos schedules se ejecutan en paralelo, el lock por fila y la revalidación impiden que ambos confirmen el mismo vencimiento si ambos usan este protocolo y la misma base. Una versión del monolito que omita el lock o la revalidación podría duplicar movimientos; el estado del ECS en producción no fue verificado.
- El monolito registra cada fallo después de liberar el lock de ejecución. Un worker competidor puede confirmar entre rollback y registro del fallo; el historial de fallo puede entonces reflejar una ejecución que no sea la última. El código Go conserva ese orden.
- Se omite SES para emails de fallo de recurrencia, conforme al límite de efectos externos del Alcance 3. El detalle está en `docs/alcance3-pendientes.md`.
- No se implementa un endpoint CRUD de recurrencias. Q16 solo ejecuta filas ya persistidas por el monolito.

## Verificación

Las pruebas puras cubren ONCE, DAILY, WEEKLY, MONTHLY, YEARLY, recorte mensual/anual, recuperación de fechas vencidas y fin inclusivo. Las pruebas PostgreSQL usan el rol aislado `bflow_go_rw`: comprueban ingreso/gasto y balance, flags `auto_generated`/`recurring`, avance de fecha, preservación de `last_failure_at`, exclusión bajo dos workers concurrentes, cuenta inactiva y pausa tras tres fallos. No se accedió a producción y la schedule no se habilitó.

## NO VERIFICADO

- Que el scheduler Spring y sus locks compartidos estén activos en la infraestructura ECS de producción.
- Estado real de cuentas, ejecuciones pendientes y schedule AWS; no se consultaron servicios remotos.
- Envío SES de emails de recurrencia, omitido por alcance.
