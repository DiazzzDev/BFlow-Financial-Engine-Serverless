# ADR-0006: transacciones y locks para el write path

- Estado: Aceptado con divergencia de atomicidad aprobada por el dueño.
- Fecha: 2026-12-24 (actualizado tras Q8)

## Contexto

Las mutaciones monetarias actualizan wallets junto con expenses, incomes o transfer. BFlow-Backend usa PESSIMISTIC_WRITE; al tomar dos wallets compara UUID mediante java.util.UUID.compareTo y adquiere locks en ese orden. Lo confirman WalletLockService, RepositoryWallet.findByIdForUpdate y ServiceTransfers.saveTransfer.

La plataforma Go tiene internal/platform/pg.WithTx y internal/idempotency.Middleware.Execute. Execute entrega el pgx.Tx de negocio y guarda la respuesta idempotente en esa misma transacción.

## Decisión

1. Cada mutación de varias filas corre en una transacción PostgreSQL; los repositories reciben pgx.Tx y ejecutan el SQL.
2. Acciones sin idempotencia usan platform/pg.WithTx. Los POST protegidos usan idempotency.Middleware.Execute, que posee la transacción; no anidar otro WithTx.
3. Para locks de wallets, primero validar acceso y luego bloquear cada wallet una sola vez, ascendente por el mismo orden signed de java.util.UUID.compareTo. Conservar rol origen/destino aunque el lock order difiera. Aplicar a transferencias, updates entre wallets y create/delete/quick de una sola wallet.
4. Reutilizar internal/idempotency en POST /api/v1/incomes y /api/v1/expenses. Categorías, budgets, wallets y PUT/PATCH/DELETE no reciben idempotencia que el monolito no usa. En transferencias conservar `/api/v1/tranfers` y no agregar auditoría; por decisión de Q13, Go habilita idempotencia solo cuando llega `Idempotency-Key`. Sin el header mantiene la conducta del commit de paridad `abc67d1`.
5. Antes de ejecutar la operación, Go toma pg_advisory_xact_lock con una huella estable del scope para que dos requests Go concurrentes de la misma key ejecuten la operación una sola vez. Los advisory locks no requieren tabla nueva.
6. El contrato compartido de idempotency_keys coincide con BFlow-Backend:
   - Header Idempotency-Key; rechazar null, vacío o whitespace. Guardar sin modificar el valor no-blanco.
   - Identidad única (idempotency_key, user_id, endpoint); endpoint es requestURI path, sin query.
   - request_hash es lowercase hex SHA-256 de los bytes crudos del request body.
   - TTL configurado por app.idempotency.ttl, default 24 horas.
   - Guardar solo respuestas 2xx, con status_code y response_body UTF-8; en replay devolver el mismo status y body. El filtro Java responde application/json. No guardar headers de respuesta.
   - Un registro vencido conserva su unique key: el monolito reejecuta la operación, pero el save no reemplaza la fila vencida. Go no debe upsert/renovarla.
7. Crear bflow_go_rw solo en testdata/seed/00_roles.sql y solo para la base aislada local. No usar ese rol en producción, Supabase, deploy ni rutas del API Gateway real.

## Divergencia autorizada y riesgo de canary

El dueño autorizó que Go confirme el write de negocio y la key juntos. En el monolito, el servicio de dominio confirma antes de que IdempotencyFilter guarde la key en otra transacción. La divergencia cambia resultados solo si falla guardar la key o con requests concurrentes de la misma key; las respuestas de éxito no cambian.

Riesgo conocido durante canary mixto: el monolito puede confirmar el write, pero todavía no insertar la key cuando Go busca el mismo (usuario, endpoint, key). Si Go gana la carrera y luego el insert monolito completa, el monolito ya pudo ejecutar el efecto de negocio; la unicidad puede evitar la segunda fila de key, pero no deshace ese write. Si la key monolito gana mientras Go persiste, Go debe revertir su write y repetir status/body guardados. El harness Q9 mide estos resultados; no se cambia el monolito.

La implementacion Go serializa requests Go con la misma key/scope mediante `pg_advisory_xact_lock`; el guardado usa `ON CONFLICT DO NOTHING` para no renovar una fila vencida. Los tests PostgreSQL verifican key opaca exacta, user/path/hash raw, TTL de 24h, status/body, rollback si falla el insert y una sola operacion bajo concurrencia.

### Divergencia autorizada Q13: idempotencia keyed de transferencias

El código del monolito declara `@RequestMapping("/api/v1/tranfers")` en `../BFlow-Backend/src/main/java/bflow/tranfers/ControllerTransfer.java:34`. `IdempotencyFilter.java:28-30` y `:52-57` protegen por prefijo `/api/v1/transfers`; `AuditFilter.java:35-37` y `:60-65` usa el mismo prefijo. La errata deja la ruta del controller sin idempotencia ni auditoría; no existe ruta `/api/v1/transfers` en ese controller. Q13 commit 1 (`abc67d1`) replica ese comportamiento. El dueño autoriza en un commit separado que Go aplique idempotencia en `/tranfers` únicamente si viene el header; sin él, status/body, escrituras, saldo y ausencia de audit/key se conservan como en el commit 1. No crear `/api/v1/transfers`.

Con header se conserva literalmente el contrato ya verificado en `IdempotencyFilter.java:63-120`, `IdempotencyService.java:52-86`, `IdempotencyProperties.java:17-23` y `IdempotencyRecord.java:49-72`: key opaca, scope `(key,user_id,requestURI path)`, SHA-256 hexadecimal del body crudo, TTL 24 horas, solo 2xx, y status/body UTF-8 para replay; no guardar headers. Go incluye el write de transferencia y la fila de idempotencia en una transacción, conforme a la divergencia de atomicidad autorizada arriba.

Riesgo conocido de canary: si el mismo request keyed llega al monolito por `/tranfers`, el monolito ignora la key y puede repetir el movimiento; Go sí la deduplica. La tabla compartida no coordina ese request porque el monolito no inserta ni consulta la key en la ruta con errata. Se necesita enrutar consistentemente las requests keyed durante el canary; no se cambia el monolito.

## Consecuencias

- Fallo real al persistir la key revierte también las filas del dominio Go.
- Dos POST Go simultáneos con el mismo scope invocan la operación una sola vez; el segundo obtiene el mismo status/body.
- La comparación Java UUID evita deadlocks con tráfico de transferencias aún atendido por el monolito.
- Las pruebas usan PostgreSQL aislado local, nunca mocks para rollback/concurrencia.
