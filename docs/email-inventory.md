# Inventario de correos

Este corte contiene siete envíos reales: dos correos de ciclo de cuenta y cinco
correos de producto/soporte. `tools/email-preview` renderiza fixtures sintéticos
con un sender en memoria; no instancia SES ni contacta destinatarios.

| Envío | Disparo y destinatario | Plantilla | Evidencia monolito → Go |
| --- | --- | --- | --- |
| Eliminación solicitada | El usuario pide borrar su cuenta; va a su email y comunica la fecha final. | `account-deletion-requested.html` (EN/ES) | `UserService.java:115`; `EmailTemplateService.java:204–227` → `internal/users/account_service.go:81`, `internal/platform/effects/account_deletion_email.go:42` |
| Eliminación cancelada | El usuario cancela dentro del periodo de espera; va al email de la cuenta. | `account-deletion-cancelled.html` (EN/ES) | `UserService.java:149`; `EmailTemplateService.java:237–256` → `internal/users/account_service.go:97`, `internal/platform/effects/account_deletion_email.go:53` |
| Invitación de wallet | Se crea una invitación; va al correo invitado con wallet, expiración y enlace de aceptación. | `wallet-invitation.html` (EN/ES) | `ServiceWalletSharing.java:348`; `EmailTemplateService.java:332–376` → `internal/wallets/write_service.go:91`, `internal/platform/effects/wallet_invitation_email.go` |
| Fallo de transacción recurrente | Una ejecución falla y el servicio registra el fallo antes de avisar al propietario. | `recurring-transaction-failed.html` (EN/ES) | `RecurringExecutionService.java:137`; `EmailTemplateService.java:392–428` → `internal/recurring/service.go:190`, `internal/platform/effects/recurring_email.go:39` |
| Recordatorio de renovación | El job selecciona una suscripción próxima a renovar; va al email de facturación del usuario. | `renewal-reminder.html` (EN/ES) | `SubscriptionRenewalScheduler.java:131`; `EmailTemplateService.java:288–316` → `internal/subscriptions/reminder_worker.go:173–174`, `internal/platform/effects/renewal_email.go:23` |
| Presupuesto compartido completado | Al completarse el periodo bajo presupuesto, se avisa a cada miembro destinatario. | `budget-group-success.html` (EN/ES) | `NotificationService.java:209–223`; `EmailTemplateService.java:441–470` → `internal/platform/effects/notification_dispatch.go:55` |
| Mensaje de contacto | Se envía el formulario; va a la dirección de soporte y contiene el email de quien lo envió. | `contact-message.html` (EN) | `ContactService.java:25`; `EmailTemplateService.java:483–509` → `internal/contact/contact.go:71`, `internal/platform/effects/contact_email.go:44` |

`internal/platform/effects/email_static_parity_test.go` comprueba frases
estáticas del monolito en las plantillas compartidas. Los tests del mailer de
eliminación verifican destinatario, asunto y plantilla solicitada/cancelada en
inglés y español. Las variables de nombre, fecha, importe, wallet y enlaces se
prueban con fixtures de mailer. Contacto tiene una sola plantilla inglesa en
ambos sistemas: es una notificación interna al equipo de soporte.

## Vista previa

Desde la raíz del repo:

```powershell
go run ./tools/email-preview --locale en
go run ./tools/email-preview --locale es
```

Cada comando imprime siete mensajes con valores de ejemplo. El correo de
contacto usa inglés también con `--locale es`, igual que la plantilla del
monolito. El sender del preview solo guarda los mensajes en memoria.

## Transporte SES

Go (`internal/platform/effects/ses.go`) y Java (`SesEmailService.java:44–71`)
envían una dirección de origen, un destinatario, asunto y HTML UTF-8; ambos no
incluyen parte de texto plano. Terraform pasa `AWS_SES_FROM_EMAIL_PARAMETER_NAME`
y limita `ses:SendEmail` a la identidad configurada. Si SES falla, el monolito
registra el fallo y conserva la notificación y la operación financiera; Go
preserva ahora ese comportamiento. La prueba de integración fuerza un rechazo
en el stub SES y compara filas, estado de presupuesto, saldo y auditoría.
Verificación de la identidad real, salida del sandbox, entregabilidad, rebotes y quejas en stage
siguen **NO VERIFICADO**; el preview no sustituye esas pruebas.
