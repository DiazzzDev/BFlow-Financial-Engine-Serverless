# ADR-0007: paridad de escrituras

- Estado: Aceptado y ejecutado en el perfil aislado de Q9 (2026-12-24).
- Fecha: 2026-12-24

## Decisión

Cada caso se corre contra dos bases PostgreSQL aisladas, una para el monolito y otra para Go. Antes de cada caso ambas se restablecen desde el mismo esquema y seed versionado. Se envía la misma identidad de usuario, ruta, método, body, headers funcionales y `Idempotency-Key` a ambos servicios. No se encadenan casos sobre datos mutados por un caso previo.

El harness compara:

1. Status HTTP y envelope de respuesta; luego JSON canónico por campos. Los UUID generados se vinculan a las filas creadas de cada base para comparar relaciones/valores sin fingir que generadores aleatorios producen el mismo UUID. Timestamps se comparan según la precisión y zona horaria que devuelve el contrato.
2. Filas creadas, actualizadas y eliminadas en las tablas del caso, incluidas `wallets` (balance e initial value), `wallet_users`, `budgets`, `expenses`, `incomes`, `transfer`, `recurring_transactions`, `notifications`, `audit_records` e `idempotency_keys` cuando corresponda.
3. Errores de validación, acceso denegado, rollback y replay idempotente: status, envelope traducido y ausencia/presencia exacta de filas y balances.

Los casos de cada slice se obtienen de los métodos y tests existentes en `Platform/BFlow-Backend`, no de los handlers Go. Se mantienen los efectos externos desactivados; los writes a `notifications`/`audit_records` sí se comparan. Quick-income POST /api/v1/incomes/quick se incluye en Q13 por decisión del dueño; comparte el prefijo idempotente incomes y bloquea/suma al wallet OWNER por default. Pruebas de concurrencia de Q12/Q13 se ejecutan adicionalmente contra la base local aislada y verifican que dos transferencias cruzadas terminen sin deadlock y con saldo total conservado.

## Aislamiento y operación

- El harness solo puede apuntar a servicios de Compose aislados. Las escrituras se limitan a `127.0.0.1:15432` o a las redes internas efímeras de Compose; no usa `BFLOW_POOLER_TEST_URL`.
- Compose usa una base separada para cada implementación, credenciales locales efímeras y redes sin salida a producción. `bflow_go_rw` solo se siembra en `testdata/seed/00_roles.sql`.
- Cada reset vuelve a cargar el mismo fixture mínimo y no reutiliza estado de otra prueba. La salida registra cantidad de casos declarados, ejecutados y pasados; cualquier fallo detiene el slice sin reparación automática.
- El comando de ejecución queda fijado en `tools/parity/README.md`. La corrida Q9 verificó 1 replay con status/body del monolito y dos casos PostgreSQL de atomicidad; la comparación de endpoints restantes se agrega por slice y solo se marca verde tras ejecutarse.
