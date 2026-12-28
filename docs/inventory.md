# Inventario del monolito BFlow

## Fuente y alcance

El checkout local `BFlow-Backend` no tiene un OpenAPI estático en `docs/api`; el directorio está vacío. Para evitar inventar, las rutas de abajo son los prefijos observados en anotaciones de controladores Java y no sustituyen el OpenAPI contractual. En particular, confirmar los payloads, query params y códigos de error contra el OpenAPI antes de migrar módulos fuera de Polar.

Tablas son las entidades/tablas principales inferidas de entidades/repositorios del módulo; las operaciones que llaman servicios compartidos pueden tocar tablas adicionales. El esquema exacto es el de Flyway del monolito. “Async” incluye colas, eventos y jobs programados.

## Módulos HTTP y dependencias

| Módulo | Endpoints observados en controladores | Tablas principales tocadas | Dependencias externas | Riesgo |
|---|---|---|---|---|
| Auth | `POST /api/v1/auth/sync`, `/password`, `/session`, `/session/restore`, `/session/logout` | `users`, `user_roles`, `auth_account`, `audit_records` | Cognito; SES para correo | Escritura de identidad/PII |
| Users | `GET /api/v1/users/me`, `PATCH /me`, `PATCH /me/picture`, `GET /{userId}/picture`, `DELETE /me`, `GET /me/export`, `POST /me/deletion/cancel` | `users`, `user_roles`, `auth_account`, `audit_records` | Cognito; S3 para foto/export si aplica | Escritura de identidad/PII |
| Wallet | `GET /api/v1/wallets`, `/{id}`, `/{id}/info`, `/{id}/expenses`, `/{id}/incomes`, `/{id}/members`; `POST /api/v1/wallets`; `PATCH /api/v1/wallets/{id}`; `PUT /api/v1/wallets/{id}/opening-balance`, `/default`; `DELETE /api/v1/wallets/{id}` | `wallets`, `wallet_users`, `wallet_invitations`, `users`, `notifications` | Cognito; SES/notifications | Escritura financiera indirecta |
| Wallet invitations | `GET /api/v1/wallets/{walletId}/collaborators/search`, `/invitations`, `/{walletId}/invitations/sent`; `POST /api/v1/wallets/{walletId}/invitations`, `/invitations/{token}/accept`, `/invitations/id/{invitationId}/accept`, `/invitations/{token}/reject`, `/invitations/id/{invitationId}/reject`; `DELETE /api/v1/wallets/invitations/{invitationId}`, `/{walletId}/members/{memberId}`, `/{walletId}/members/me` | `wallets`, `wallet_users`, `wallet_invitations`, `users`, `notifications` | Cognito; SES/notifications | Escritura financiera indirecta |
| Expenses | `POST /api/v1/expenses`, `/api/v1/expenses/quick`; `PUT`, `DELETE /api/v1/expenses/{id}` | `expenses`, `wallets`, `categories`, `budgets`, `notifications`, `idempotency_keys` | Cognito | Escritura financiera |
| Incomes | `POST /api/v1/incomes`, `/api/v1/incomes/quick`; `PUT`, `DELETE /api/v1/incomes/{id}` | `incomes`, `wallets`, `categories`, `budgets`, `notifications`, `idempotency_keys` | Cognito | Escritura financiera |
| Transfers | `GET /api/v1/tranfers`, `/api/v1/tranfers/{id}`, `/api/v1/tranfers/wallet/{walletId}`; `POST /api/v1/tranfers` (el prefijo tiene esa grafía en el controlador) | `transfer`, `wallets`, `wallet_users`, `idempotency_keys` | Cognito | Escritura financiera crítica; bloqueo de wallets |
| Transaction history / CSV | `GET /api/v1/transactions`, `/api/v1/wallets/{walletId}/transactions`; `POST /api/v1/import/csv` | `expenses`, `incomes`, `transfer`, `wallets`, `categories`, `merchant_patterns` | Cognito | Lectura / escritura financiera CSV |
| Budgets | `GET /api/v1/budgets`, `/{id}/detail`, `/wallet/{walletId}`, `/{id}/status`, `/wallet/{walletId}/summary`; `POST /api/v1/budgets`; `PATCH`, `DELETE /api/v1/budgets/{id}` | `budgets`, `wallets`, `categories`, `expenses`, `incomes`, `notifications` | Cognito; SES/notifications | Escritura financiera indirecta |
| Categories | `GET`, `POST /api/v1/categories` | `categories`, `merchant_patterns` | Cognito | Escritura de configuración |
| Dashboard | `GET /api/v1/dashboard/balance`, `/averages`, `/recent-activity`, `/budgets-health` | `wallets`, `budgets`, `expenses`, `incomes`, `transfer` | Cognito | Lectura |
| Subscriptions / plans / payment webhooks | `GET /api/v1/plans`, `/api/v1/plans/{id}`, `/api/v1/subscriptions`, `/api/v1/subscriptions/current`; `POST /api/v1/subscriptions/checkout`, `/portal`; `PATCH /api/v1/subscriptions/{id}/cancel`; `POST /api/v1/webhooks/polar`, `/webhooks/polar`, `/api/v1/webhooks/wompi` | `subscriptions`, `plans`, `features`, `plan_features`, `payments`, `processed_payment_events`, `users` | Polar, Wompi, Cognito; SES en recordatorios | Escritura de estado de pago / async |
| Receipts | `POST /api/v1/receipts`, `/upload`, `/{id}/confirm`; `GET /api/v1/receipts/{id}`; `DELETE /api/v1/receipts/{id}` | `receipt_uploads`, `stored_files`, `expenses`, `incomes`, `wallets`, `categories` | S3, SQS, SNS, Textract, Cognito | Async / escritura financiera al confirmar |
| Gmail imports | `GET /api/v1/integrations/gmail/status`, `/connect`, `/callback`, `/imports`; `POST /api/v1/integrations/gmail/sync`; `DELETE /api/v1/integrations/gmail` | `gmail_integrations`, `gmail_imports`, `gmail_oauth_states`, `expenses`, `incomes`, `wallets`, `categories` | Gmail API, Cognito, S3, SQS, Textract | Async / escritura financiera al importar |
| Recurring | `POST`, `GET /api/v1/recurring`, `/wallet/{walletId}`, `/{id}`; `PUT /api/v1/recurring/{id}`; `PATCH /api/v1/recurring/{id}/activate`, `/deactivate`, `/end-date`; `DELETE /api/v1/recurring/{id}` | `recurring_transactions`, `wallets`, `expenses`, `incomes`, `budgets` | Cognito; SES/notifications | Async / escritura financiera programada |
| Files | `POST /api/v1/files/presigned-upload`, `/{id}/complete`; `GET /api/v1/files/{id}/download` | `stored_files`, `users`, `idempotency_keys` | S3, Cognito | Escritura de metadatos/archivos |
| Notifications | `GET /api/v1/notifications`, `/unread-count`; `PATCH /api/v1/notifications/{id}/read`; `POST /api/v1/notifications/devices`; `DELETE /api/v1/notifications/devices` | `notifications`, `notification_device_tokens` | Cognito; Firebase/SES según canal | Escritura no financiera |
| Contact | `POST /api/v1/contact` | Sin tabla de dominio identificada | SES | Async / envío de correo |
| Legal | `GET /api/v1/legal/{documentType}` | Documentos del backend; no se identificó tabla | Ninguna externa identificada | Lectura |

### Nota sobre endpoints

La lista agrupa rutas por controlador y abrevia los prefijos comunes en algunas celdas; no reconstruye query params ni esquemas JSON. Consultar el OpenAPI para confirmar la lista, clasificar cada operación y validar los códigos de respuesta antes de enrutar tráfico al Go.

## Procesamiento asíncrono y schedulers

| Módulo / proceso | Cadencia o evento observado | Dependencias | Riesgo |
|---|---|---|---|
| Wallet invitation cleanup | Cada 12 minutos | PostgreSQL | Async / estado de acceso |
| Rate-limit cleanup | `fixedRate` definido por constantes de la clase | PostgreSQL | Async / protección de API |
| Idempotency cleanup | Cada 4 horas | PostgreSQL | Async / integridad contra reintentos |
| Account hard deletion | Diario a las 03:00 | PostgreSQL, Cognito | Async / irreversible, PII |
| Stored-file cleanup | Cada 12 horas | PostgreSQL, S3 | Async / borrado de archivos |
| Gmail OAuth-state cleanup | Diario a las 03:20 | PostgreSQL | Async |
| Gmail auto sync | Delay de 10 minutos, inicio tras 1 minuto | Gmail API, PostgreSQL, SQS/Textract/S3 | Async |
| Recurring transaction scheduler | Cada 5 minutos | PostgreSQL, wallets/transactions | Async / escritura financiera |
| Subscription renewal/reminders | Dos tareas cada 15 minutos y una tarea diaria a las 06:30 | PostgreSQL, proveedor de pago, SES | Async / pago y acceso |
| Receipt OCR request/result workers | Polling SQS; recepción de resultados SNS/Textract | SQS, SNS, Textract, S3, PostgreSQL | Async |
| Gmail import worker | SQS y finalización Textract | SQS, Gmail API, Textract, S3, PostgreSQL | Async / escritura financiera |

Los horarios provienen de `@Scheduled` y los workers SQS/SNS observados en el código local. No se asignan todavía a un servicio AWS; su migración se planifica en el alcance 5 (o alcance 4 para OCR/importación).

## Riesgo de integridad / compatibilidad

- El webhook Polar actual verifica HMAC sobre el cuerpo crudo, rechaza timestamp con antigüedad mayor a 300 s y hace `INSERT ... ON CONFLICT DO NOTHING` en `processed_payment_events(event_id)`.
- `idempotency_keys` es una protección distinta: `(idempotency_key, user_id, endpoint)`, hash SHA-256 del cuerpo, replay de respuesta 2xx, TTL predeterminado 24 h y conflicto si el body cambia.
- Transferencias requieren además transacción de DB y bloqueo pesimista de wallets en orden determinista de UUID (ADR-0003 local); una clave idempotente no sustituye el bloqueo.
- Go no cambia tablas ni ejecuta migraciones. Ver [ADR-0002](adr/0002-acceso-a-supabase-desde-lambda.md) para cuestiones del pooler que siguen sin verificar.


Wompi ya no forma parte del alcance de réplica; su webhook se excluye del inventario objetivo. Polar permanece sujeto a paridad y verificación.

Wallet Invitations: handlers implementados en serverless para 11/11 operaciones HTTP inventariadas; confirmar paridad de efectos SES/FCM antes de cutover.
