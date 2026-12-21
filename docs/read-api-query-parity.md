# Paridad de consultas — API GET Alcance 2

Las respuestas de las 20 rutas se comparan campo por campo en
[`parity-harness.md`](./parity-harness.md). Este documento registra qué hace
JPA/Hibernate y cómo se conserva en las consultas explícitas pgx. Todos los
predicados de identidad pertenecen al SQL de Go; no se cargan resultados de
otras wallets para filtrarlos en memoria.

| Ruta | Semántica JPA/Hibernate | Implementación pgx y paridad |
|---|---|---|
| `GET /api/v1/dashboard/balance` | `findWalletIdsByUserId`, suma de balances y sumas de income/expense desde el primer día del mes hasta hoy. `walletId` requiere membership. El porcentaje del conjunto es balance actual frente a `actual - income + expenses`; para una wallet se devuelve `null`. | Agregados SQL por usuario/membership y rango `date`; el filtro de wallet se incluye en el mismo predicado. Porcentaje exacto, redondeo HALF_EVEN a 2 decimales. |
| `GET /api/v1/dashboard/averages` | Sumas YTD, mes actual y mes anterior por `wallet_users`; media YTD dividida entre número de mes, escala 2 HALF_EVEN; porcentaje de cambio frente al mes anterior. | Una agregación filtrada por fechas para incomes y otra para expenses, limitada por subquery de memberships. |
| `GET /api/v1/dashboard/recent-activity` | `RepositoryExpense.searchRecent` y `RepositoryIncome.searchRecent`, título/descripción con `LIKE`, orden `date DESC, createdAt DESC`, límite clamped 1–50, combinación estable y límite final. No incluye transfers. | `UNION ALL` sobre solo wallets autorizadas, mismos filtros, signos, campos relacionados y orden por fecha/creación; para empates de ambas fuentes se da precedencia a EXPENSE como en la concatenación Java. |
| `GET /api/v1/dashboard/budgets-health` | `findByUserId`, cálculo de cada presupuesto y orden por porcentaje DESC, `updatedAt` DESC; máximo 3. El nombre es wallet/category, ambos separados por ` · `, o `Budget`. | Una consulta de presupuestos del usuario con suma correlacionada; cálculo monetario/status en Go y orden estable. Sin consulta por cada presupuesto. |
| `GET /api/v1/wallets` | `RepositoryWalletUser` + `WalletSpecs`; solo membership propia. `query`, `role` y `scope` limitan el conjunto autorizado; `MINE` es una membership y `SHARED` más de una. `Pageable` aplica filtros, sort y página. | `wallet_users.user_id` es predicado obligatorio en conteo y contenido; count de miembros en subconsulta SQL; sort validado y paginación SQL. |
| `GET /api/v1/wallets/{id}` | Wallet solicitada unida a la membership del usuario; incluye rol, default y número de miembros. | `JOIN wallet_users` por wallet y user ID en la consulta de contenido. |
| `GET /api/v1/wallets/{id}/info` | Estadísticas de la wallet (última actividad, gasto máximo, gastos del mes, total de transacciones, saldo inicial y próximas recurrentes). | Subconsultas SQL agregadas y una consulta para recurrentes; ambas verifican membership en SQL. Las transacciones incluyen transfers de entrada o salida. |
| `GET /api/v1/wallets/{id}/expenses` | Conteo y página de todos los gastos de la wallet accesible, `Pageable` y DTO resumen. | Conteo/página sobre `expenses`, con membership como `EXISTS`; no restringe por creador. |
| `GET /api/v1/wallets/{id}/incomes` | Conteo y página de todos los ingresos de la wallet accesible, `Pageable` y DTO resumen. | Conteo/página sobre `incomes`, con membership como `EXISTS`; no restringe por creador. |
| `GET /api/v1/wallets/{id}/members` | Todas las filas `wallet_users` de la wallet tras comprobar membership del solicitante. | Lista todos los miembros, pero la propia consulta también exige que el solicitante siga siendo miembro. |
| `GET /api/v1/transactions` | `RepositoryTransactionHistory` combina EXPENSE, INCOME y TRANSFER. Solo wallets del usuario; transferencias visibles si cualquiera de los extremos es miembro. `filterWalletId` para transfers usa `from_wallet_id`; el monto de transfer se firma según la wallet consultada. | CTE `wallet_scope` por `wallet_users`, `UNION ALL` de ramas explícitas, filtros dinámicos y conteo/página SQL. Orden efectivo `date DESC` o `amount DESC`; sort no permitido vuelve al orden `txn_date DESC`. Categorías no incluyen transfers. |
| `GET /api/v1/wallets/{walletId}/transactions` | Mismo historial limitado a una wallet con membership. Transferencias pueden incluir la wallet contraparte y su nombre. | Mismo CTE, además `wallet_scope.wallet_id = walletId`; la membership se integra al SQL del historial. |
| `GET /api/v1/budgets` | `BudgetSpecification` filtra siempre por `budget.user_id` más `query`, wallet, categoría, scope, periodo/status; `BudgetService.toResponse` no calcula `spent`, `remaining` ni `percentage` (son `null`) y usa estado persistido. | Conteo y página con los mismos filtros y owner obligatorio. Proyección sin suma financiera innecesaria; campos de cálculo JSON `null`. |
| `GET /api/v1/budgets/{id}/detail` | `getOwnedBudget` exige ID+owner; `BudgetCalculationService` calcula spent/status/remaining y el detalle consulta gastos del periodo, tendencia diaria y cinco recientes. El `LocalDate` usa `America/El_Salvador`; categoría global calcula spent con wallets del dueño y misma moneda. | Consulta de owner y aggregate por fecha/calendario en zona de negocio; detalle reciente ordenado por fecha/creación. Categoría global para `spent` usa wallets del owner con moneda igual; el detalle conserva el alcance JPA de todas las wallets del owner para categoría. |
| `GET /api/v1/budgets/wallet/{walletId}` | Requiere membership y retorna todos los budgets asociados a la wallet, aunque los haya creado otro miembro; calcula cada uno. | `b.wallet_id` más membership en la consulta; suma por presupuesto en SQL y cálculo de estado en Go. |
| `GET /api/v1/budgets/{id}/status` | `getOwnedBudget` exige ID+owner y devuelve `BudgetCalculationService.calculate`. | Owner incluido en lookup SQL; presupuesto ajeno e inexistente son el mismo 404. |
| `GET /api/v1/budgets/wallet/{walletId}/summary` | Reutiliza `getBudgetsByWallet`: membership y todos los budgets de la wallet, incluidos los de otros miembros; agrega estados y montos calculados. | Misma pertenencia y conjunto en SQL; totales se agregan en Go usando aritmética racional exacta. |
| `GET /api/v1/categories` | Catálogo global vía `ServiceCategory`; el filtro de seguridad exige JWT, sin resolver usuario explícito ni verificar estado ACTIVE. | Selección explícita de columnas del catálogo. No se restringe por usuario/estado, igual que el monolito. |
| `GET /api/v1/notifications` | `findByUserIdOrderByCreatedAtDesc`, sin `validateUserActive`. | Columnas de respuesta, `WHERE user_id = sub-resuelto`, orden `created_at DESC`. |
| `GET /api/v1/notifications/unread-count` | Conteo de `user_id` y `read = false`, sin `validateUserActive`. | `count(*)` con ambos predicados en SQL. |

## Contrato de parámetros y límites observados

- Spring `Pageable` recibe `page`, `size` y uno o más `sort` en HTTP, aunque
  OpenAPI generado lo describe como objeto `pageable`.
- `BudgetSearchRequest` se bindea como parámetros individuales, no como query
  `filter`. El nombre del filtro es `query`, no el ejemplo obsoleto `name`.
- Los valores por defecto de paginación y el envelope se verifican en el
  harness. Go reproduce la precisión ISO-8601 de Jackson (0/3/6/9 dígitos
  fraccionarios), por lo que el diff compara todos los campos exactamente y
  solo descarta el `timestamp` raíz, explicado en el documento del harness.

## Fuentes JPA consultadas

`dashboard/service/ServiceDashboard.java`,
`wallet/service/ServiceWallet.java`,
`wallet/repository/spec/WalletSpecs.java`,
`common/financial/RepositoryTransactionHistory.java`,
`budget/services/BudgetService.java`,
`budget/services/BudgetCalculationService.java`,
`budget/repository/spec/BudgetSpecification.java`,
`category/ServiceCategory.java` y
`notifications/NotificationService.java` del checkout hermano `BFlow-Backend`.
