# ADR-0002: Acceso a Supabase PostgreSQL desde Lambda

- **Estado:** Aceptado, con parámetros de Supabase pendientes de verificación
- **Fecha:** 2026-12-14

## Contexto

El monolito y las Lambdas comparten Supabase PostgreSQL. Flyway sigue siendo propiedad exclusiva del monolito: Go no ejecuta Flyway, no define migraciones y no cambia el esquema. Las escrituras de Go deben usar únicamente columnas/tablas que el monolito ya haya creado.

Una Lambda puede escalar más rápido que el límite de conexiones de la base compartida. Cada entorno de ejecución conserva su propio pool de `pgx`; no existe un pool global compartido entre Lambdas.

## Decisión

1. Usar la URL del **pooler de Supabase en modo transacción** almacenada como SSM Standard SecureString. La aplicación recibe el nombre del parámetro en una variable de entorno y lo lee con `ssm:GetParameter(WithDecryption=true)` al iniciar el entorno; el valor se mantiene solo en memoria por entorno Lambda. La rotación no invalida automáticamente el valor de entornos ya calientes; requiere reciclarlos/desplegar una versión nueva. Terraform no lee ni escribe valores secretos y por ello no los guarda en state.
2. No asociar las Lambdas a una VPC solo para acceder a Supabase público; se evita introducir NAT Gateway. Exigir conexión TLS en la URL (por ejemplo, `sslmode=require`).
3. Configurar `pgxpool` con `MinConns=0`, `MaxConns=1` por entorno por defecto, cierre de conexiones ociosas tras un minuto y duración máxima de 30 minutos. `DB_POOL_MAX_CONNS` solo se incrementa tras verificar límites y concurrencia.
4. Usar `pgx.QueryExecModeSimpleProtocol`, sin caché de sentencias preparadas del lado del cliente; no cambiar el `search_path`, crear tipos ni ejecutar sentencias de preparación persistentes. Las operaciones que requieran atomicidad usan transacciones explícitas.
5. Si se configura `reserved_concurrent_executions`, el límite superior aproximado de conexiones de una función es `concurrencia reservada × DB_POOL_MAX_CONNS`; sin reserva, Lambda puede escalar hasta sus cuotas y límites de cuenta. La concurrencia debe acordarse con la capacidad real del pooler antes del despliegue.

## Compatibilidad y puntos NO VERIFICADOS

- **Verificado solo localmente —** PgBouncer 1.24.0 (`pool_mode=transaction`,
  `max_prepared_statements=0`) accepted the repository's pgx simple-protocol
  transaction, parameterized SQL, and `INSERT ... ON CONFLICT` probe against a
  disposable local PostgreSQL 16 container. See
  [pgbouncer-local-validation.md](../pgbouncer-local-validation.md). Esto no
  confirma la configuración ni los límites del pooler de Supabase.
- **NO VERIFICADO —** host, puerto, formato exacto de URL y disponibilidad del pooler transaccional del proyecto Supabase. Se confirma con el connection string del proyecto y una conexión de prueba desde una ejecución efímera en la región prevista.
- **NO VERIFICADO —** comportamiento del pooler del proyecto con la versión de `pgx` y `QueryExecModeSimpleProtocol`, incluidos `BEGIN/COMMIT` y `INSERT ... ON CONFLICT`. La compatibilidad genérica se comprobó localmente; falta la prueba de integración controlada contra el pooler de staging y verificar que no se filtran transacciones entre conexiones.
- **NO VERIFICADO —** conexiones máximas permitidas y límites de Lambda/Supabase para el plan activo. Se confirma revisando la pantalla de Database Settings/Pooler y haciendo una prueba de concurrencia gradual, observando errores de conexión antes de fijar la concurrencia reservada.
- **NO VERIFICADO —** que el endpoint de Supabase permita acceso de salida desde la región elegida sin configuración de red adicional. Se confirma con una invocación Lambda de prueba sin VPC.

La opción `simple_protocol` se eligió para evitar dependencia de sentencias preparadas del lado servidor en un pooler transaccional; no se presenta como comportamiento confirmado del proyecto hasta pasar esas pruebas.

## Consecuencias

- Sin recursos con coste fijo de red ni base de datos, y con pool por entorno mínimo.
- La reserva de concurrencia puede proteger Postgres, pero puede throttlear webhooks; si se activa, Polar debe reintentar ante respuestas `429/5xx`.
- La tabla `processed_payment_events` y `idempotency_keys` son propiedad del esquema gobernado por Flyway; la Lambda solo escribe en ellas.

