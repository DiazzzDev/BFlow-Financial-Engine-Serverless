# Alcance 3: efectos externos pendientes

Los writes locales que el monolito realiza en `notifications` y `audit_records` sí forman parte de la paridad. No se implementan conexiones ni entregas externas en este alcance.

| Efecto observado en el monolito | Disparador | Tratamiento Go |
| --- | --- | --- |
| Email de SES para aviso, presupuesto crítico/excedido y cierre exitoso | `NotificationService.sendBudgetWarning`, `sendBudgetCritical`, `sendBudgetExceeded`, `sendBudgetSuccess` y cierre grupal desde `BudgetService.evaluateOne` | Omitir SES. Mantener la fila correspondiente en `notifications` y `audit_records` si el caso la produce. |
| Push Firebase Cloud Messaging | `NotificationCreatedEvent` publicado después de guardar una notificación y atendido por `FcmNotificationListener` | Omitir FCM. Mantener el write in-app en `notifications`. |
| Email de invitación a wallet | `ServiceWalletSharing.inviteMember` / `sendInvitation` | La invitación completa está excluida del Alcance 3. No implementar SES ni alta vía invitación. |
| Notificación in-app de invitación a wallet | `NotificationService.sendWalletInvitation` para usuarios registrados | La invitación completa está excluida; no crear ni aceptar `wallet_invitations` en estos slices. |

En las rutas write actualmente enumeradas no se encontró otro envío de SQS o Gmail que deba clonarse. Si al caracterizar una ruta aparece otro efecto externo, se agrega aquí antes de implementarlo.
