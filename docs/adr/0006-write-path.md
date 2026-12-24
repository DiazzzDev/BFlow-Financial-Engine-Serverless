# ADR-0006: transacciones y locks para el write path

- Estado: Aceptado para la implementación Go; la divergencia de idempotencia descrita en “Pendiente de paridad” bloquea slices hasta resolverla.
- Fecha: 2026-12-24

## Contexto

Las mutaciones monetarias actualizan la fila del wallet junto con `expenses`, `incomes` o `transfer`. El monolito bloquea wallets con `PESSIMISTIC_WRITE`; al tomar dos, compara `UUID` mediante `java.util.UUID.compareTo` y adquiere los locks en ese orden. El checkout de `BFlow-Backend` confirma ese patrón en `WalletLockService`, `RepositoryWallet.findByIdForUpdate` y `ServiceTransfers.saveTransfer`.

La plataforma Go ya tiene `internal/platform/pg.WithTx` para comenzar, confirmar y revertir una transacción pgx, y `internal/idempotency.Middleware.Execute` para insertar la respuesta idempotente dentro de una transacción que también entrega a la operación.

## Decisión

1. Cada mutación que toca varias filas ejecuta todos sus cambios en una transacción PostgreSQL. Los repositorios reciben `pgx.Tx`; ningún service/handler abre una segunda conexión para completar parcialmente una operación.
2. Las operaciones sin idempotency usan `platform/pg.WithTx`. Las rutas POST financieras protegidas usan `idempotency.Middleware.Execute`, que es el dueño de esa transacción y pasa su `pgx.Tx` a la operación; no se anida otro `WithTx`.
3. Si una operación necesita bloquear wallets, primero resuelve/valida el acceso de negocio y después bloquea cada wallet una sola vez, en orden ascendente idéntico a `java.util.UUID.compareTo` (comparación signed de los dos segmentos de 64 bits). La respuesta conserva el rol de origen/destino aunque el orden de lock sea distinto. Un wallet individual se bloquea una vez.
4. La transferencia y los updates que mueven una entrada entre wallets bloquean ambos antes de leer el balance para modificarlo. Create/delete y quick-expense bloquean el único wallet. No se inventan locks para categorías o budgets si el monolito no los toma.
5. Reutilizar `internal/idempotency` en POST `/incomes`, `/expenses` y `/transfers`; el key se limita por usuario y endpoint y el hash se calcula de los bytes exactos del body. Categorías, budgets, wallets y PUT/PATCH/DELETE no reciben protección idempotente que el monolito no tiene.
6. Crear el rol `bflow_go_rw` únicamente en `testdata/seed/00_roles.sql` y solo para la base aislada local. Las Lambdas de escritura usan su propio rol mínimo; este ADR no autoriza writes a Supabase/producción, deploy ni rutas reales de API Gateway.

## Pendiente de paridad

En el monolito, `IdempotencyFilter` deja que el controller termine y después persiste `idempotency_keys` en otra transacción. En Go, `Execute` comparte la transacción de negocio y del key. Un fallo al guardar el key o dos POST concurrentes con el mismo key pueden cambiar las filas resultantes. Los casos normales de éxito/replay se caracterizarán; no se marcará slice terminado ni se aceptará una diferencia en esos casos límite sin registrar y resolver el resultado. No se cambia el comportamiento del monolito.

## Consecuencias

- Los cambios del balance y de su transaction row revierten juntos.
- Transferencias cruzadas usan un orden total estable mientras haya canary dividido entre monolito y Go.
- Tests de concurrencia deben ejecutar sobre PostgreSQL aislado local y comprobar balance conservado, no contra un mock.
- La diferencia temporal del key exige capturar error a mitad, replay, conflicto y llamadas concurrentes en el harness de Q9.
