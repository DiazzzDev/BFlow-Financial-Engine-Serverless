# ADR-0013: compatibilidad de tokens Gmail y fan-out de auto-sync

- Estado: Aceptado para Q25; las llamadas a AWS externas siguen sin verificación de stage.
- Fecha: 2026-12-29.
- Alcance: seis operaciones Gmail, OAuth refresh-token, auto-sync programado y consumidor de importaciones.

## Decisión

Conservar exactamente el contrato KMS del monolito: alias `alias/bflow-gmail-refresh-tokens`, texto UTF-8, Base64 estándar y contexto `purpose=bflow-gmail-refresh-token`. Go usa `github.com/aws/aws-sdk-go-v2/service/kms` para `Encrypt`/`Decrypt` y `github.com/aws/aws-sdk-go-v2/service/secretsmanager` para `GetSecretValue`, que lee el secreto OAuth existente. No se crea una clave ni un secreto nuevo. El uso de estos dos clientes AWS se limita a la compatibilidad necesaria del proveedor de credenciales de Gmail.

Separar la ejecución de `gmailAutoSync`: el scheduler con el lock monolítico inserta estado idempotente y produce un mensaje FIFO por cuenta; el consumidor conserva lookback de un día y máximo de 100 mensajes. Concurrencia máxima 5, `MessageGroupId=user_id`, DLQ después de cinco recepciones. `gmail_auto_sync_jobs` (V48 serverless-only) registra `logical_run_id`, usuario, integración y estado; la deduplicación de imports por correo sigue en `gmail_imports`. Las dos schedules permanecen `DISABLED`.

## Evidencia del contrato

- `BFlow-Backend/src/main/java/bflow/gmail/service/GmailTokenCipher.java` define alias, contexto, codificación Base64 y bytes UTF-8.
- `BFlow-Backend/src/main/java/bflow/gmail/service/GmailOAuthService.java` usa ese cifrado al guardar y leer el refresh token.
- `internal/gmail/token_cipher.go` replica dichos campos; `internal/gmail/token_cipher_test.go` inspecciona las entradas KMS con un fake.
- `internal/gmail/repository_auto_sync.go`, `internal/gmail/auto_sync_worker.go` y `terraform/gmail.tf` implementan la clave persistente, la cola FIFO y el límite 5.

## Verificación pendiente

El test local confirma los parámetros del contrato en código, no descifra un ciphertext de la clave AWS existente. La clave/alias en la cuenta objetivo, el secreto OAuth, las cuotas de Gmail, KMS/Secrets Manager, Gmail API, SQS, S3, Textract, SNS, SES/FCM, stage y producción quedan **NO VERIFICADO**. No ejecutar `terraform apply` ni habilitar schedules desde este bloque.
