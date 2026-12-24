# Alcance 3: efectos externos pendientes

Los writes locales que el monolito realiza en `notifications` y `audit_records` sí forman parte de la paridad. No se implementan conexiones ni entregas externas en este alcance.

| Efecto observado en el monolito | Disparador | Tratamiento Go |
| --- | --- | --- |
| Email de SES para aviso, presupuesto crítico/excedido y cierre exitoso | `NotificationService.sendBudgetWarning`, `sendBudgetCritical`, `sendBudgetExceeded`, `sendBudgetSuccess` y cierre grupal desde `BudgetService.evaluateOne` | Omitir SES. Mantener la fila correspondiente en `notifications` y `audit_records` si el caso la produce. En la prueba aislada, una quick-expense de $800 disparó el aviso y SES falló por DNS; el monolito devolvió 500 y revirtió la transacción. La paridad exitosa quick usa $30, debajo del umbral, y una prueba solo Go verifica el aviso in-app sin SES. La ruta de fallo del proveedor externo queda como divergencia documentada y no verificada en Go. |
| Push Firebase Cloud Messaging | `NotificationCreatedEvent` publicado después de guardar una notificación y atendido por `FcmNotificationListener` | Omitir FCM. Mantener el write in-app en `notifications`. |
| Email de invitación a wallet | `ServiceWalletSharing.inviteMember` / `sendInvitation` | La invitación completa está excluida del Alcance 3. No implementar SES ni alta vía invitación. |
| Notificación in-app de invitación a wallet | `NotificationService.sendWalletInvitation` para usuarios registrados | La invitación completa está excluida; no crear ni aceptar `wallet_invitations` en estos slices. |

En las rutas write actualmente enumeradas no se encontró otro envío de SQS o Gmail que deba clonarse. Si al caracterizar una ruta aparece otro efecto externo, se agrega aquí antes de implementarlo.

## Limpiezas y jobs programados fuera de este slice

| Job observado en `../BFlow-Backend` | Frecuencia del monolito | Tratamiento |
|---|---|---|
| `IdempotencyCleanupTask.purgeExpiredKeys` | cada 4 horas | Incluido en `cmd/maintenance`; su EventBridge Scheduler permanece DISABLED hasta el corte final. |
| `WalletInvitationCleanupTask.expireOverdueInvitations` | cada 12 minutos | Omitido: invitaciones y tabla `wallet_invitations` quedan fuera del Alcance 3. |
| `AccountHardDeletionTask.run` | diario a las 03:00 | Omitido: auth, usuarios y borrado de cuentas quedan fuera del Alcance 3. |
| `GmailOAuthStateCleanupTask.removeExpiredStates` | diario a las 03:20 | Omitido: Gmail queda fuera del Alcance 3. |
| `StoredFileCleanupTask.purgeOrphanedFiles` | cada 12 horas | Omitido: archivos y almacenamiento quedan fuera del Alcance 3. |
| `SubscriptionRenewalScheduler` (flag, reconcile y reminders) | cada 15 minutos / diario 06:30 | Omitido: suscripciones, pagos y correo quedan fuera del Alcance 3. |
| `GmailAutoSyncScheduler.synchronizeConnectedAccounts` | delay fijo de 10 minutos | Omitido: Gmail queda fuera del Alcance 3. |
| `RateLimitCleanupTask.cleanup` | limpieza periódica de buckets en memoria | Omitido: no mantiene filas PostgreSQL del Alcance 3; el throttling de API Gateway es separado. |
| `RecurringScheduler.runRecurring` | cada 5 minutos | Q16 lo implementa con lock/avance del monolito; schedule DISABLED mientras opere ECS. Se omite `EmailTemplateService`/SES al notificar fallos. |

Los archivos fuente y expresiones cron de la tabla se auditaron directamente
en el checkout local del monolito. Los jobs omitidos no se activan desde la
Lambda de mantenimiento.
