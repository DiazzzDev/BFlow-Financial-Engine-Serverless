# Plan de refactor estructural

**Estado: Fase 0 aprobada para iniciar Fase 1.** No se reescribe lógica ni se
modifica el monolito. La secuencia de ejecución debe conservar los contratos
JSON, query params, códigos y orden observables, verificándolos tras cada
dominio con la suite de paridad.

## Estructura objetivo y responsabilidades

Los tamaños son estimaciones máximas de planificación por archivo, incluyendo
comentarios. Ningún objetivo de producción excede 200 líneas; si el SQL supera
la estimación se separa por responsabilidad, no se concentra en un archivo
genérico.

Todos los dominios dependen hacia `platform`, nunca entre sí; dashboard hace
sus propias consultas. Solo repositories importan pgx y ejecutan SQL nombrado;
solo los handlers importan el adaptador HTTP. Services usan interfaces
consumidoras y no importan pgx ni `aws-lambda-go`. Los comandos hacen wiring
sin switch por `Domain`. El SQL de `ORDER BY` concatena únicamente columnas
provenientes de una whitelist.

| Archivo(s) | Responsabilidad (una frase por archivo) | Líneas estimadas |
|---|---|---:|
| `internal/platform/apigw/request.go` | Normaliza método, RouteKey, parámetros, query, headers y claims del evento HTTP API v2. | 100 |
| `internal/platform/apigw/middleware.go` | Compone validaciones de método, claims, usuario, UUID y membresía en el orden actual. | 150 |
| `internal/platform/httpx/envelope.go` | Serializa el envelope de éxito/error con las claves y timestamps actuales. | 100 |
| `internal/platform/httpx/errors.go` | Traduce errores tipados a status, código y mensaje sin acoplar negocio a AWS. | 100 |
| `internal/platform/i18n/language.go` | Resuelve `Accept-Language` con las reglas de calidad actuales. | 80 |
| `internal/platform/i18n/catalog.go` | Mantiene el catálogo español/inglés y sus claves de respuesta. | 100 |
| `internal/platform/money/decimal.go` | Define Decimal, JSON y escaneo SQL sin perder precisión. | 130 |
| `internal/platform/money/rounding.go` | Implementa modos HALF_UP/HALF_EVEN con escalas y errores de rango explícitos. | 120 |
| `internal/platform/money/percentage.go` | Calcula porcentajes reutilizables con política de redondeo explícita. | 80 |
| `internal/platform/paging/page.go` | Parsea solicitudes y construye respuestas paginadas compatibles con Spring. | 140 |
| `internal/platform/paging/order.go` | Genera orden SQL solo con columnas permitidas por cada dominio. | 90 |
| `internal/platform/timex/instant.go` | Conserva precisión Jackson para serialización/escaneo de instantes. | 80 |
| `internal/platform/timex/business_month.go` | Resuelve zona y rangos de mes/año de negocio actuales. | 100 |
| `internal/platform/pg/query.go` | Define `Queryer`/`QueryRower` en el lado consumidor de la DB. | 50 |
| `internal/platform/pg/pool.go` | Crea y cierra el pool con TLS y límites de conexión actuales. | 120 |
| `internal/platform/pg/tx.go` | Proporciona transacciones con rollback/commit explícitos. | 80 |
| `internal/platform/pg/values.go` | Convierte valores nullable de pgx sin repetir mapeadores. | 80 |
| `internal/platform/secrets/ssm.go` | Resuelve configuración y secretos de AWS usados por el wiring. | 80 |
| `internal/platform/logging/logging.go` | Construye el logger `slog` para los procesos Lambda. | 50 |
| `internal/authz/read.go` | Aplica identidad, cuenta activa y reglas existentes de acceso a wallets/budgets. | 180 |
| `internal/categories/routes.go` | Declara las rutas GET de categorías por RouteKey. | 50 |
| `internal/categories/handler.go` | Adapta el request normalizado de categorías a `httpx`. | 70 |
| `internal/categories/service.go` | Ejecuta el caso de uso de listar categorías. | 60 |
| `internal/categories/repository.go` | Ejecuta la consulta SQL del catálogo de categorías. | 70 |
| `internal/categories/dto.go` | Define el DTO y mapea columnas nullable a JSON. | 70 |
| `internal/categories/errors.go` | Declara errores tipados de categorías si los casos de uso los requieren. | 40 |
| `internal/notifications/routes.go` | Declara lista y unread-count por RouteKey. | 50 |
| `internal/notifications/handler.go` | Adapta ambos requests de notificaciones a `httpx`. | 80 |
| `internal/notifications/service.go` | Ejecuta los dos casos de uso de lectura de notificaciones. | 70 |
| `internal/notifications/repository.go` | Ejecuta list/count SQL y mapea nullable de notificaciones. | 80 |
| `internal/notifications/dto.go` | Define respuestas de notificación con los mismos nulos y timestamps. | 70 |
| `internal/notifications/errors.go` | Declara errores tipados de notificaciones si los casos de uso los requieren. | 40 |
| `internal/wallets/routes.go` | Declara las seis rutas de wallet por RouteKey. | 70 |
| `internal/wallets/handler.go` | Traduce IDs, query y resultados de wallet a transporte HTTP. | 160 |
| `internal/wallets/service.go` | Aplica autorización y coordina operaciones de wallet mediante interfaces. | 140 |
| `internal/wallets/repository.go` | Ejecuta SQL de lista, detalle, miembros e información de wallet. | 180 |
| `internal/wallets/activity_repository.go` | Ejecuta consultas paginadas de gastos e ingresos. | 150 |
| `internal/wallets/dto.go` | Define respuestas de wallet y mapea filas sin cambiar opcionales. | 180 |
| `internal/wallets/errors.go` | Declara errores tipados de wallet y acceso denegado. | 60 |
| `internal/transactions/routes.go` | Declara historial global y por wallet por RouteKey. | 50 |
| `internal/transactions/handler.go` | Adapta filtros paginados y resultados de transacción a `httpx`. | 120 |
| `internal/transactions/service.go` | Autoriza el alcance y coordina el historial de transacciones. | 120 |
| `internal/transactions/repository.go` | Ejecuta count/fetch y delega filas al mapper de DTO. | 120 |
| `internal/transactions/query.go` | Valida filtros y construye SQL con whitelist de orden. | 180 |
| `internal/transactions/dto.go` | Mapea filas del UNION a la respuesta transaccional. | 170 |
| `internal/transactions/errors.go` | Declara errores tipados de filtros y acceso. | 50 |
| `internal/budgets/routes.go` | Declara lista, detalle/status, wallet y summary por RouteKey. | 70 |
| `internal/budgets/handler.go` | Adapta los cinco requests de budget a `httpx`. | 140 |
| `internal/budgets/service.go` | Aplica propiedad/membresía y coordina cálculos y lecturas. | 150 |
| `internal/budgets/repository.go` | Ejecuta consultas nombradas para budgets, lista y summary. | 180 |
| `internal/budgets/detail_repository.go` | Carga agregados diarios y cinco actividades recientes. | 100 |
| `internal/budgets/calc.go` | Calcula porcentaje, estado, período, tendencia y proyección sin IO. | 160 |
| `internal/budgets/dto.go` | Mapea filas y conserva las formas list/detail/status actuales. | 170 |
| `internal/budgets/errors.go` | Declara errores tipados de budget y propiedad no encontrada. | 60 |
| `internal/dashboard/routes.go` | Declara las cuatro rutas de dashboard por RouteKey. | 50 |
| `internal/dashboard/handler.go` | Adapta query params y resultados de dashboard a `httpx`. | 130 |
| `internal/dashboard/service.go` | Coordina lecturas y cálculos propios del dashboard. | 140 |
| `internal/dashboard/repository.go` | Ejecuta sus consultas SQL sin importar otros dominios. | 180 |
| `internal/dashboard/calc.go` | Calcula promedios, porcentajes y orden de salud como funciones puras. | 150 |
| `internal/dashboard/dto.go` | Define y mapea respuestas del dashboard. | 150 |
| `internal/dashboard/errors.go` | Declara errores tipados de dashboard. | 50 |
| `internal/polar/payload.go` | Decodifica payloads Polar y normaliza sus valores sin tocar DB. | 120 |
| `internal/polar/resolver.go` | Resuelve usuario y suscripción a través de interfaces del dominio. | 140 |
| `internal/polar/transitions.go` | Aplica transiciones de suscripción como función pura y determinista. | 160 |
| `internal/polar/repository.go` | Encapsula SQL de idempotencia, resolución y persistencia Polar. | 190 |
| `internal/polar/service.go` | Orquesta la transacción y conserva idempotencia/orden de eventos. | 150 |
| `internal/polar/handler.go` | Valida firma HTTP y adapta errores y respuesta de webhook. | 110 |
| `internal/polar/signature.go` | Verifica firmas Polar y tolerancia temporal actuales. | 80 |
| `internal/polar/errors.go` | Declara errores del contrato de webhook sin dependencia HTTP. | 50 |
| `cmd/categories/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de categories. | 35 |
| `cmd/notifications/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de notifications. | 35 |
| `cmd/wallets/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de wallets. | 35 |
| `cmd/transactions/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de transactions. | 35 |
| `cmd/budgets/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de budgets. | 35 |
| `cmd/dashboard/main.go` | Conecta secretos, pool, repository, service, handler y `lambda.Start` de dashboard. | 35 |
| `cmd/subscription-webhooks/main.go` | Conecta Polar, pool, secretos, handler y `lambda.Start`. | 50 |

La Fase 0 propone no crear `calc.go` vacíos para categories, notifications,
wallets o transactions porque no hay cálculos puros existentes que mover; se
requiere aprobación de esta excepción a la plantilla del dominio. `transactions`
conserva SQL auxiliar en `query.go` para que su repository no mezcle parseo y
construcción. Un dominio no importa a otro; ninguna lógica compartida se
traslada a un paquete común. Ningún archivo `helpers.go`, `utils.go` o
`common.go` se crea. `internal/idempotency` se conserva sin consumidores
hasta Alcance 3.

## Mapeo de funciones existentes

Cada grupo nombra todas las funciones existentes de los archivos que se
reubican; el destino indicado separa transporte, caso de uso, consulta, mapeo o
cálculo sin cambiar sus expresiones ni semántica.

| Origen y funciones actuales | Destino |
|---|---|
| `readapi/bootstrap.go`: `Start` | Se elimina el switch común; cada `cmd/<dominio>/main.go` hace wiring explícito. |
| `readapi/handler.go`: `NewHandler`, `Handle` | Constructor por dominio y router APIGW; se conserva orden método → claims → búsqueda de ruta → autorización. |
| `readapi/handler.go`: `listCategories`, `listNotifications`, `unreadNotificationCount` | `categories`/`notifications` handlers llaman services; SQL pasa a sus repositories y filas a DTOs. |
| `readapi/handler.go`: `success`, `successLocalized`, `writeAuthzError`, `walletDenied`, `badRequest`, `writeError`, `internalError` | `httpx` y `i18n`; las diferencias actuales de código/mensaje por dominio quedan explícitas. |
| `readapi/handler.go`: `requestLanguage`, `localizedMessage` | `platform/i18n/language.go`, `catalog.go`. |
| `readapi/handler.go`: `requestQuery`, `walletRoute`, `validUUID`, `queryInt` | `apigw.Request`, tabla `wallets/routes.go`, validador APIGW y parser de `paging`. |
| `readapi/wallets.go`: `decimalNumber.MarshalJSON`, `decimalNumber.Scan` | `money.Decimal` con el mismo formato JSON/SQL y precisión. |
| `readapi/wallets.go`: `listWallets`, `walletDetail`, `walletMembers`, `walletExpenses`, `walletIncomes`, `walletInfo` | Handlers por operación; services; repositories (actividad aparte); DTOs conservan nulos/orden. |
| `readapi/wallets.go`: `transactionEntitySortColumns`, `sqlOrder`, `numericText` | Whitelist de `wallets`/`paging`, y conversión SQL de `pg`. |
| `readapi/transactions.go`: `transactionRoute`, `transactionWalletRoute` | `transactions/routes.go` con `RouteKey` y `PathParameters`. |
| `readapi/transactions.go`: `listTransactions` | `parseFilters` → `buildQuery` en `transactions/query.go` → repository fetch/mapRows → `paging`. |
| `readapi/transactions.go`: `transactionMessageKey`, `transactionSort` | Mapeo de DTO/servicio y whitelist de orden de `transactions`. |
| `readapi/transactions.go`: `uuidQueryList`, `dateQueryValue`, `instantQueryValue`, `decimalQueryValue` | Parser puro de filtros en `transactions/query.go`, con mismos errores y normalización. |
| `readapi/transactions.go`: `textPointer` | Conversión nullable de `platform/pg`. |
| `readapi/budgets.go`: `listBudgets`, `budgetsByWallet`, `budgetByID`, `budgetSummary` | Handlers delgados, casos de uso y `budgets/repository.go`; detalle consulta por separado. |
| `readapi/budgets.go`: `scanBudgetRow`, `budgetMetadata` | `budgets/dto.go`. |
| `readapi/budgets.go`: `calculateBudget`, `roundRationalHalfUp`, `addDecimal` | `budgets/calc.go` usando `money`; cualquier cambio de resultado queda bloqueado a la decisión ADR-0004. |
| `readapi/budgets.go`: `budgetSortColumns`, `optionalUUID`, `optionalEnum` | Whitelist del repository y parseo de filtros del service. |
| `readapi/budgets.go`: `budgetRoute`, `parseBudgetRoute` | `budgets/routes.go` por `RouteKey` y parámetros `{id}`/`{walletId}`. |
| `readapi/budget_detail.go`: `budgetDetail` | Se vuelve orquestación de carga y cálculos separados; sin respuesta HTTP desde la capa de dominio. |
| `readapi/budget_detail.go`: `budgetPeriodEnd`, `roundDecimalHalfUp`, `multiplyDecimal` | Período en cálculo de `budgets`/`timex`; proyección en `budgets/calc.go` y `money`. |
| `readapi/dashboard.go`: `dashboardRoute` | `dashboard/routes.go` más handler y middleware. |
| `readapi/dashboard.go`: `dashboardBalance`, `dashboardAverages`, `dashboardRecent`, `dashboardBudgetsHealth`, `dashboardDateTotal` | Use cases/services y consultas propias de `dashboard/repository.go`; no se importa `budgets`. |
| `readapi/dashboard.go`: `businessMonthRange`, `yearAndMonthRanges` | `platform/timex/business_month.go`. |
| `readapi/dashboard.go`: `decimalRat`, `dashboardPercentageChange`, `percentageChange`, `roundDecimalHalfEven`, `roundRationalHalfEven`, `sortBudgetHealth` | `dashboard/calc.go` y `platform/money`, con HALF_EVEN según ADR-0004. |
| `polar/service.go`: `ContractError.Error`, `ContractError.Unwrap` | `polar/errors.go`, conservando `errors.Is/As` y causas. |
| `polar/service.go`: `NewService`, `Process` | `polar/service.go` con interfaces del repository y transacción inyectadas. |
| `polar/service.go`: `resolveUser`, `resolveSubscription`, `findSubscription` | Reglas de selección en `resolver.go`; lectura SQL en `repository.go`. |
| `polar/service.go`: `shouldDeactivateFree`, `applySubscription` | `transitions.go` puro; las pruebas cubren cada tipo y orden de evento. |
| `polar/service.go`: `deactivateFreeSubscription`, `saveSubscription` | `repository.go`, con SQL como constantes nombradas. |
| `polar/service.go`: `object`, `value`, `text`, `parseInstant`, `instantOr`, `stringOr` | `payload.go` o `platform/timex` si es un tipo temporal compartido. |
| `polar/service.go`: `validUUID`, `textPointer`, `timePointer` | Validación `platform/apigw`; conversión nullable `platform/pg`. |
| `polar/handler.go`: `NewHandler`, `Handle`, `error`, `header` | Transporte Polar y `httpx`; normalización de headers en APIGW cuando aplique. |
| `polar/signature.go`: `VerifySignature`, `secretKeys` | `polar/signature.go` sin cambio de contrato. |
| `readapi/instant.go`: `instantTime.MarshalJSON`, `instantTime.Scan` | `platform/timex.Instant`. |
| `readapi/paging.go`: `parsePageRequest`, `pageResult` | `platform/paging`, conservando defaults, límites y forma JSON de Spring. |
| `authz/read.go`: `RequiresActiveAccount`, `ResolveUserID`, `WalletIDs`, `RequireWalletMember`, `RequireBudgetOwner` | Se mantienen en `authz`; interfaces `Queryer` se importan de `platform/pg`. |
| `db/pool.go`: `Open`, `requireTLS`, `maxConnections` | `platform/pg/pool.go`. |
| `claims/cognito.go`: `FromHTTPAPI`, `FromJWTClaims` | Normalizador `platform/apigw/request.go`. |
| `response/response.go`: `Success`, `Error`, `JSON`, `Marshal` | `platform/httpx/envelope.go` y `errors.go`. |
| `secrets/ssm.go`: `Value`, `Resolve`, `boolPointer` | `platform/secrets/ssm.go`. |

## Ruteo por RouteKey

Las claves esperadas son una coincidencia 1:1 con `local.read_routes` en
`terraform/main.tf`; Terraform se lee para reconciliar, no se modifica en este
refactor:

| Dominio | RouteKeys actuales |
|---|---|
| categories | `GET /api/v1/categories` |
| notifications | `GET /api/v1/notifications`; `GET /api/v1/notifications/unread-count` |
| dashboard | `GET /api/v1/dashboard/balance`; `GET /api/v1/dashboard/averages`; `GET /api/v1/dashboard/recent-activity`; `GET /api/v1/dashboard/budgets-health` |
| wallets | `GET /api/v1/wallets`; `GET /api/v1/wallets/{id}`; `GET /api/v1/wallets/{id}/info`; `GET /api/v1/wallets/{id}/expenses`; `GET /api/v1/wallets/{id}/incomes`; `GET /api/v1/wallets/{id}/members` |
| transactions | `GET /api/v1/transactions`; `GET /api/v1/wallets/{walletId}/transactions` |
| budgets | `GET /api/v1/budgets`; `GET /api/v1/budgets/{id}/detail`; `GET /api/v1/budgets/{id}/status`; `GET /api/v1/budgets/wallet/{walletId}`; `GET /api/v1/budgets/wallet/{walletId}/summary` |

El adaptador toma `RouteKey` y `PathParameters` del evento, no reconstruye rutas
desde `RawPath`. Antes de desplegar se compara el conjunto exacto de claves
contra Terraform y se actualizan tests que construyen eventos manualmente.
Para conservar errores, el middleware valida método antes de claims y claims
antes de resolver ruta, tal como hace hoy `Handle`. El servicio recibe
`userID`/`walletID` ya autorizados; los detalles del mensaje/código para wallet
denegada permanecen específicos del endpoint. Las funciones de ruta dejan de
devolver triples `(response, error, handled)`.

## Fases, validación y riesgos

1. **Hojas de plataforma:** mover pg/Queryer, money, paging, i18n, timex,
   apigw y httpx con tests unitarios. ADR-0004 y los hallazgos negativos deben
   aprobarse antes de unificar `HALF_UP`.
2. **RouteKey:** sustituir los parseadores de ruta; verificar las 20 claves en
   tabla y la secuencia de errores/middleware contra paridad.
3. **Dominios:** categories → notifications → wallets → transactions →
   budgets → dashboard. Tras cada uno, comparar paridad y ejecutar métricas;
   al terminar wallets, detenerse y reportar antes/después para validar el
   patrón. `listTransactions` separa parseFilters/buildQuery/fetch/mapRows/page;
   `budgetDetail` separa carga, período, tendencia y proyección.
4. **Polar:** separar payload, resolver, transiciones puras, repository y
   orquestación; conservar deduplicación por event id y descarte estricto de
   eventos fuera de orden.
5. **Barreras:** linter/CI fijados, límite de tamaño, archtest con `go/parser` y
   cobertura por paquete.

Riesgos principales: cambios en orden de autorización y status; `nil` frente a
listas vacías en JSON; escalas y empates de redondeo, especialmente negativos;
precisión de instantes; orden estable de SQL/paginación; claves routeKey con
parámetros nombrados distintos; e idempotencia/transiciones Polar. Cada cambio
de expresión debe justificarse en su commit y no se cambia comportamiento sin
aprobación.
