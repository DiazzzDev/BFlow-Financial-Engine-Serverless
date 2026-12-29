# Diseño futuro: fan-out de jobs con SQS

Diseño solamente. No se crean colas, workers ni cambios de código en este bloque. Se aplicará cuando se migren `gmailAutoSync`, `accountHardDeletion` y `sendRenewalReminders`, después de documentar paridad y revisar los efectos externos de cada worker.

## Forma común

- El productor crea un mensaje por usuario elegible con `job_name`, `user_id`, `logical_run_id` e `idempotency_key`.
- Usar una cola FIFO por job y `MessageGroupId=user_id`, para evitar ejecuciones simultáneas del mismo usuario. La deduplicación de cinco minutos de SQS no reemplaza el registro persistente de idempotencia.
- El consumidor registra en base de datos una clave estable por acción lógica, conserva estado `IN_PROGRESS`/`COMPLETED` y no vuelve a ejecutar una clave completada. Cuando el proveedor ofrece idempotencia, pasarle esa misma clave. El worker maneja una recepción por lote (`batch size = 1`) y reporta fallos individuales para reintento.
- Reservar concurrencia por función y fijar `MaximumConcurrency` en la fuente SQS. Punto de partida: Gmail 5, hard deletion 2 y recordatorios 5. Ajustar con cuotas de Gmail/Wompi/SES y duración medida antes de habilitar.
- Cada cola tiene DLQ, `maxReceiveCount = 5`, retención de 14 días y `visibility timeout` de al menos seis veces el timeout del worker. Alarmar en mensajes visibles y DLQ; redrive solo después de resolver la causa.
- SQS ofrece entrega al menos una vez. Un corte entre un efecto externo exitoso y el registro `COMPLETED` puede repetir ese efecto si el proveedor no acepta una clave idempotente. La paridad debe definir y probar ese caso antes de desplegar cada worker.

## Gmail auto sync

Un mensaje por usuario con integración `CONNECTED` y wallet configurada. La clave lógica usa usuario, integración y ventana de sincronización; se mantiene el lookback de un día y el máximo actual de 100 mensajes por cuenta. Concurrencia máxima inicial: 5. Reusar la unicidad de importación por mensaje de Gmail para que una recepción repetida no cree transacciones duplicadas; enviar errores permanentes a DLQ y reintentar errores transitorios.

## Hard deletion de cuenta

Un mensaje por cuenta cuyo periodo de gracia de 30 días venció. La clave usa usuario y `deletion_requested_at`, no solo el ID aleatorio del mensaje. Concurrencia máxima inicial: 2 por el volumen variable de filas, borrados S3 y llamada a Cognito. Hacer el borrado reentrante para que un usuario ya eliminado en Cognito/S3 no bloquee la finalización; conservar el registro de etapa y fallo para reintentar una cuenta sin repetir trabajo ya completado.

## Recordatorios de renovación

Un mensaje por usuario y ciclo de renovación elegible, con clave basada en usuario, suscripción y `next_billing_at`. Mantener las ventanas de 14 días anual y 3 días mensual. Concurrencia máxima inicial: 5. Registrar la clave antes del envío y guardar el resultado de checkout, email y notificación por separado para reanudar sin repetir un paso que ya concluyó. Si el resultado del envío queda incierto y el proveedor no ofrece idempotencia, retener el mensaje para revisión en vez de reintentar automáticamente un posible duplicado.
