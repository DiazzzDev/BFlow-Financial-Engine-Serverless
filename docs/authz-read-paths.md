# Autorización en rutas de lectura — Alcance 2

**Estado:** contrastado con el código local del monolito; no sustituye una
comparación con el OpenAPI desplegado.  
**Principio de implementación:** el API Gateway valida el JWT de Cognito; Go
obtiene `sub`, lo resuelve en `users.cognito_sub` y aplica en SQL las mismas
restricciones que los servicios JPA. Nunca se acepta un `userId` del query,
path o body como identidad del solicitante.

## Reglas compartidas observadas

- `CurrentUserService` resuelve el sujeto Cognito a `users.id` mediante
  `RepositoryUser.findByCognitoSub`. Si no existe usuario, el monolito falla
  antes de consultar el recurso.
- La pertenencia a una wallet es una fila de `wallet_users` con el par
  `(wallet_id, user_id)`. Tanto `OWNER` como `MEMBER` cuentan como miembros;
  el enum actual solo define esos dos roles. No existe un rol de wallet
  "solo lectura"; ambas clases pueden leer.
- Wallets compartidas no tienen una regla de propietario para lecturas: los
  miembros ven recursos de la wallet según las reglas de cada endpoint. Las
  comprobaciones de propietario para modificar/eliminar wallets no aplican a
  estas rutas GET.
- Los servicios que llaman `validateUserActive` requieren que
  `users.status = 'ACTIVE'`. El estado `PENDING_DELETION` también es rechazado.
  Esa validación no está presente en todos los GET: se especifica por ruta
  abajo.
- No hay borrado lógico vigente de wallet que deba filtrarse: la entidad
  `Wallet` no tiene campo de borrado y la migración V22 elimina el campo
  temporal `wallets.status` agregado por V21. `ServiceWallet.deleteWallet`
  elimina la wallet. No se debe inventar un filtro por estado de wallet.
- Un ID no autorizado jamás amplía el conjunto permitido. Las restricciones
  de identidad/pertenencia deben formar parte de la consulta SQL, no aplicarse
  después de cargar resultados.
- Los handlers reutilizan `internal/authz` para resolver el sujeto, validar el
  estado de cuenta y comprobar membership/ownership. Las consultas de wallets,
  presupuestos por wallet, dashboard con wallet filter y transacciones vuelven
  a incluir el predicado de membership/owner en el SQL que lee los datos, para
  que una revocación concurrente no convierta un check previo en acceso.

## Política por endpoint

| Endpoint | Identidad / cuenta activa | Regla de acceso a datos |
|---|---|---|
| `GET /api/v1/dashboard/balance` | `sub` → usuario existente y activo | Sin `walletId`, solo wallets con membership del usuario (`OWNER` o `MEMBER`). Con `walletId`, debe estar en ese conjunto; si no, el monolito lanza `WalletAccessDeniedException`. |
| `GET /api/v1/dashboard/averages` | Usuario activo | Agrega solo las wallets del usuario en `wallet_users`, incluidas compartidas. |
| `GET /api/v1/dashboard/recent-activity` | Usuario activo | Actividad de ingresos/gastos solo de wallets donde el usuario tiene membership. |
| `GET /api/v1/dashboard/budgets-health` | Usuario activo | Solo budgets cuyo `budgets.user_id` es el usuario. No hereda los budgets de otro miembro de una wallet compartida. |
| `GET /api/v1/wallets` | Usuario activo | Solo sus filas de `wallet_users`; query/role/scope filtran ese conjunto, nunca lo amplían. `MINE` significa una sola fila de miembro en la wallet y `SHARED` más de una, independientemente del rol. |
| `GET /api/v1/wallets/{id}` | Usuario activo | Requiere fila exacta `(wallet_id, user_id)` en `wallet_users`. |
| `GET /api/v1/wallets/{id}/info` | Usuario activo | Requiere la misma membership exacta; las estadísticas son wallet-wide. |
| `GET /api/v1/wallets/{id}/expenses` | Usuario activo | Requiere membership exacta; después devuelve gastos de toda la wallet, no solo los creados por el solicitante. |
| `GET /api/v1/wallets/{id}/incomes` | Usuario activo | Requiere membership exacta; después devuelve ingresos de toda la wallet, no solo los creados por el solicitante. |
| `GET /api/v1/wallets/{id}/members` | Usuario activo | Requiere membership exacta; cualquier miembro puede ver todos los miembros y los campos expuestos por `WalletMemberResponse`. |
| `GET /api/v1/transactions` | Usuario activo | La lista autorizada de wallets procede de `wallet_users` del usuario. Gastos/ingresos deben pertenecer a esas wallets; transferencias se incluyen si el `from_wallet_id` o `to_wallet_id` pertenece al conjunto. `filterWalletId`, contributorIds, fechas, categorías y montos solo filtran ese conjunto. |
| `GET /api/v1/wallets/{walletId}/transactions` | Usuario activo | Requiere membership exacta. La búsqueda queda limitada a esa wallet; transferencias pueden mostrar los datos de la wallet contraparte tal como hace la consulta JPA. |
| `GET /api/v1/budgets` | Usuario activo | Siempre `budgets.user_id = userId`; los filtros dinámicos de nombre, wallet, categoría, scope, periodo y status no alteran esta condición. |
| `GET /api/v1/budgets/{id}/detail` | Usuario activo | Requiere que el budget cumpla `budgets.id = id AND budgets.user_id = userId`; un budget ajeno se trata como no encontrado. El detalle global de categoría suma gastos en las wallets a las que pertenece el propietario del budget. |
| `GET /api/v1/budgets/wallet/{walletId}` | Usuario activo | Primero requiere membership exacta en `wallet_users`; después devuelve todos los budgets asociados a esa wallet, incluidos los creados por otro miembro. Esta es la semántica JPA actual. |
| `GET /api/v1/budgets/{id}/status` | Usuario activo | Requiere `budgets.id = id AND budgets.user_id = userId`; un budget ajeno se trata como no encontrado. |
| `GET /api/v1/budgets/wallet/{walletId}/summary` | Usuario activo | Reutiliza `getBudgetsByWallet`: membership exacta y resumen de todos los budgets de esa wallet, incluidos los de otros miembros. |
| `GET /api/v1/categories` | JWT autenticado; no hace resolución explícita a usuario ni `validateUserActive` en el controlador/servicio | Catálogo global de `categories`; no está particionado por usuario. El filtro de seguridad global sí requiere autenticación. |
| `GET /api/v1/notifications` | `sub` → usuario existente; no llama `validateUserActive` | Solo `notifications.user_id = userId`, ordenadas por `created_at DESC`. No usa membership de wallet. |
| `GET /api/v1/notifications/unread-count` | `sub` → usuario existente; no llama `validateUserActive` | Cuenta solo `notifications.user_id = userId AND read = false`. |

### Errores de autorización y recursos ausentes

- Para wallets, el monolito busca primero la membership exacta y lanza acceso
  denegado si no existe; un UUID ajeno, inexistente o sin membership sigue esa
  misma rama de autorización. `AccessDeniedException` mapea a HTTP 403 con
  `FORBIDDEN`; el dashboard con wallet filter y budget por wallet usan
  `WalletAccessDeniedException` y mapean a HTTP 403 con
  `WALLET_ACCESS_DENIED`. No convertirlo en una consulta de datos global
  seguida de un filtro en memoria.
- Para budget detail/status, la consulta es por ID **y** propietario; si no
  hay coincidencia lanza `BudgetNotFoundException`, de modo que budget ajeno
  e inexistente son indistinguibles en ese flujo. El handler de
  `BudgetNotFoundException` debe confirmarse en el `GlobalExceptionHandler`;
  el lookup que hace `getOwnedBudget` lanza not found.
- El usuario inexistente por `CurrentUserService` devuelve HTTP 404,
  `RESOURCE_NOT_FOUND`. Una cuenta no activa dispara `IllegalStateException`
  y mapea a HTTP 409, `CONFLICT`. El entry point para JWT ausente/invalidado
  responde HTTP 401 con envelope, sin código estable; su mensaje fijo está en
  inglés.

## Pruebas negativas requeridas

Para cada ruta de wallet, probar que un usuario activo sin membership no
recibe datos de una wallet ajena; incluir wallet inexistente y, puesto que no
existe soft-delete vigente, una wallet borrada permanentemente. Para rutas
budget por ID, probar budget ajeno e inexistente; para rutas budget por
wallet, probar miembro ajeno y wallet inexistente. Probar también usuarios
`SUSPENDED`, `PENDING_DELETION` y `DELETED` en las rutas que llaman
`validateUserActive`, y documentar por separado las rutas que actualmente no
lo hacen. No inventar un rol read-only: `WalletRole` solo contiene `OWNER` y
`MEMBER`.

## Fuentes de código inspeccionadas

Checkout local `BFlow-Backend`, solo lectura:

- `auth/services/CurrentUserService.java`,
  `auth/services/UserService.java` y `auth/repository/RepositoryUser.java`
- `wallet/service/ServiceWallet.java`,
  `wallet/repository/RepositoryWalletUser.java`,
  `wallet/repository/spec/WalletSpecs.java` y `wallet/enums/WalletRole.java`
- `dashboard/service/ServiceDashboard.java`
- `common/financial/ServiceTransactionHistory.java` y
  `common/financial/RepositoryTransactionHistory.java`
- `budget/ControllerBudget.java`, `budget/services/BudgetService.java` y
  `budget/repository/spec/BudgetSpecification.java`
- `category/ControllerCategory.java`/`ServiceCategory.java` y
  `notifications/ControllerNotification.java`/`NotificationService.java`
- Flyway V21/V22 y entidad `wallet/entities/Wallet.java` (sin estado de
  borrado en la entidad vigente).

La especificación OpenAPI no está guardada en `docs/api`; el monolito indica
que se sirve dinámicamente en `/v3/api-docs/frontend-api`. La disponibilidad
de ese documento y los status/envelopes concretos de excepciones deben
confirmarse antes de declarar paridad contractual.
