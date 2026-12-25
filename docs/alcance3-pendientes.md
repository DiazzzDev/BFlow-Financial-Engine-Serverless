# Estado de efectos externos del Alcance 3

Q20 ya no omite los efectos observados en los writes financieros. Los puertos,
adaptadores y fakes están en `internal/platform/effects`; el ADR-0010 lista los
módulos y operaciones. El código de entrega existe, pero los proveedores reales
quedan **NO VERIFICADO**.

| Efecto del monolito | Disparador observado | Implementación Go Q20 | Verificación |
| --- | --- | --- | --- |
| SES: presupuesto warning, critical, exceeded y success; éxito grupal | `NotificationService.sendBudgetWarning`, `sendBudgetCritical`, `sendBudgetExceeded`, `sendBudgetSuccess`; `BudgetService.evaluateOne` | SESv2 `SendEmail`; mensajes simples conservan asunto/cuerpo, y `budget-group-success` usa el HTML localizado del monolito. El envío ocurre antes del commit, igual que el monolito: el error revierte el write financiero y la notificación. | Fakes y paridad de respuesta/filas para la ruta local de fallo. Entrega SES real **NO VERIFICADO**. |
| FCM al guardar una notificación | `NotificationCreatedEvent` y `FcmNotificationListener` (`AFTER_COMMIT`) | OAuth2/FCM HTTP v1 con stdlib, payload de título/cuerpo/datos, hasta cuatro reintentos solo para 503 y desactivación de token no registrado; se llama después del commit. | Fakes prueban payload, cache, reintentos y token inválido. FCM real **NO VERIFICADO**. |
| SES: fallo de gasto recurrente | `RecurringExecutionService.notifyFailure` y `EmailTemplateService.sendRecurringFailedEmail` | El contador/razón se confirma en una transacción separada y después se envía el HTML localizado `recurring-transaction-failed`. | Fakes prueban asunto, estados e idioma. SES real **NO VERIFICADO**. |
| S3 y Cognito admin | Presigned uploads/downloads; operaciones de administración de usuario en slices posteriores | Adaptadores tipados y fake clients; no se cablean a rutas Q20 que todavía no existen. | Pruebas de inputs, método/URL firmados y políticas de usuario externo. Llamadas reales **NO VERIFICADO**. |

La inspección de `ServiceIncome`, `QuickIncomeService` y operaciones CRUD de
budgets no encontró avisos por ingresos ni por cambios directos de presupuesto.
El quick-income tampoco genera notificación. Los gastos normales, edición y
borrado de gastos, quick-expense y gastos recurrentes sí pueden disparar los
avisos de presupuesto; el mapa v2 refleja SES/FCM en las rutas HTTP de gastos.

Las notificaciones de invitación wallet, autenticación/perfil, pagos,
suscripciones, archivos, recibos, OCR y Gmail siguen en sus slices Q21-Q26;
ninguno está excluido de la migración total.
