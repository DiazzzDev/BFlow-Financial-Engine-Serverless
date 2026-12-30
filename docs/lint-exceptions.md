# Excepciones puntuales de complejidad

El reporte de referencia `golangci-lint-local-2026-12-30.txt` tenía 93
hallazgos: `revive` 50, `gocognit` 15, `gocyclo` 16, `errcheck` 6,
`staticcheck` 5 y `funlen` 1. La clasificación por riesgo y resolución fue:

| Linter | Cantidad inicial | Riesgo | Resolución |
| --- | ---: | --- | --- |
| `errcheck` | 6 | Medio: cierres, rollback y liberación podían perder fallos secundarios. | Cada error se comprueba; `errors.Join` conserva el error original. Se añadieron casos para cierre HTTP y rollback. |
| `staticcheck` | 5 | Bajo: asignación muerta, condición equivalente o capitalización de errores. | Se eliminó `SA4006`, se reescribió `QF1001` de forma equivalente y se normalizó texto interno de errores. |
| `revive` | 50 | Bajo: faltaban comentarios en símbolos públicos. | Se añadieron comentarios sin cambiar lógica ni API. |
| `funlen` | 1 | Bajo/medio: función larga con orden de dominio y pruebas de paridad. | Se mantiene excepción por función cuando partirla ocultaría el contrato probado. |
| `gocognit` | 15 | Medio: lógica de autorización, patch financiero y transiciones de proveedor. | Solo se refactorizó lo mecánico; las demás excepciones se limitan a la función y explican el orden requerido. |
| `gocyclo` | 16 | Medio: ramas que ordenan fallos HTTP, seguridad o efectos. | Las excepciones puntuales conservan esa secuencia y cada una tiene razón junto al directive. |

El archivo de referencia informa 93 porque limita los diagnósticos mostrados por
linter. Una ejecución de diagnóstico sin ese límite encontró 311 avisos
`revive` de comentarios públicos adicionales; también se corrigieron. El
objetivo es `golangci-lint run` sin `--new` en cero, no ocultar la cola anterior.

Se corrigieron los errores de retorno comprobando los cierres y preservando el
error primario con `errors.Join`, se eliminó la consulta muerta, se simplificó
la condición booleana equivalente y se añadieron comentarios de API. No se
desactivó ningún linter ni se excluyó ningún directorio. Las excepciones que
siguen son locales a la función, tienen motivo junto a `//nolint` y no cambian
el umbral global.

| Archivo y función | Linter | Motivo de conservar la función unida |
| --- | --- | --- |
| `cmd/authz/main.go:authorize` | `funlen`, `gocognit`, `gocyclo` | El orden de validación de Cognito, audiencia y origen define la decisión del authorizer. |
| `internal/budgets/filters_test.go:TestParseFilter` | `gocognit`, `gocyclo` | Una matriz verifica aliases, límites y errores del filtro como un único contrato. |
| `internal/budgets/write_service.go:validateBudgetWrite` | `gocognit`, `gocyclo` | Crear y actualizar tienen orden de validación observable distinto. |
| `internal/categories/write_test.go:TestCreateCategoryCharacterization` | `gocognit`, `gocyclo` | El test mantiene juntos los casos caracterizados contra el monolito. |
| `internal/platform/effects/fcm_test.go:TestFCMAdapterSignsOAuthAssertionAndSendsHTTPv1Message` | `gocognit`, `gocyclo` | Un flujo valida la firma OAuth y el cuerpo HTTP exacto enviado a FCM. |
| `internal/platform/i18n/i18n.go:Language` | `gocognit`, `gocyclo` | La negociación conserva precedencia de headers y fallback del monolito. |
| `internal/platform/joblock/interoperability_test.go:TestShedLockInteroperability` | `gocognit`, `gocyclo` | El caso cubre adquisición de ambos runtimes y limpieza del lock compartido. |
| `internal/transactions/service_test.go:TestServiceAuthorizationStopsBeforeRepository` | `gocognit` | El test verifica la matriz de autorización y que el repositorio no se invoque. |
| `internal/transactions/write_update.go:postgresWriteRepository.Update` | `gocognit`, `gocyclo` | Las comprobaciones de dueño, transacción e idempotencia deben conservar su secuencia. |
| `internal/wallets/invitations_repository.go:postgresWriteRepository.RespondInvitation` | `gocognit` | Token, vencimiento y membresía se validan dentro del mismo lock transaccional. |
| `internal/wallets/write_members_repository.go:postgresWriteRepository.RemoveMember` | `gocognit` | Remoción ajena y salida propia comparten transacción y reglas de ownership. |
| `internal/authn/jwt.go:Verifier.key` | `gocyclo` | Actualización de JWKS y validación RSA son una sola frontera de seguridad. |
| `internal/budgets/write_handler.go:decodeBudgetWrite` | `gocyclo` | Contenido, query y diferencias create/update comparten precedencia de errores. |
| `internal/budgets/write_repository_helpers.go:mergeBudgetWrite` | `gocyclo` | Los campos opcionales conservan la semántica de patch y NULL de SQL. |
| `internal/files/service.go:signatureType` | `gocyclo` | La detección de formatos compara firmas binarias sin decodificar el contenido. |
| `internal/platform/effects/notification_dispatch_test.go:TestNotificationDispatcherUsesMonolithBudgetTemplateAndFCMContract` | `gocyclo` | El escenario comprueba dispatch, plantilla, reintento y resultado FCM juntos. |
| `internal/platform/paging/paging.go:ParseRequest` | `gocyclo` | Defaults, cotas, orden y aliases legacy forman un contrato de parsing. |
| `internal/polar/signature.go:VerifySignature` | `gocyclo` | Validar antigüedad y HMAC en orden conserva los rechazos del webhook. |
| `internal/polar/subscription_state.go:applySubscription` | `funlen`, `gocyclo` | Las transiciones de evento actualizan estado y timestamps con una precedencia común. |
| `internal/receipts/result_worker.go:OCRService.Complete` | `gocyclo` | Completar OCR conserva el orden de notificación, transacción y reintento. |
| `internal/session/handler_test.go:TestEstablishRefreshesTokensAndSetsVersionScopedCookies` | `gocyclo` | Un solo caso comprueba rotación y atributos de todas las cookies por versión. |
| `internal/transactions/write_validation.go:decodeWriteBody` | `gocyclo` | El decoder conserva content-type y compatibilidad del formulario legacy. |
| `internal/transactions/write_validation.go:validateWriteFields` | `gocyclo` | El orden de errores localizados se mantiene para cada variante financiera. |
| `tools/parity/budget_wallet_rejections_test.go:TestWriteParityBudgetWalletRejections` | `funlen`, `gocognit` | Un fixture común compara cada rechazo HTTP y ambos estados de base de datos. |
| `tools/parity/budget_wallet_write_test.go:TestWriteParityBudgetCRUD` | `funlen` | El flujo CRUD comparte fixtures para comparar la misma transición en ambas bases. |
| `tools/parity/budget_wallet_write_test.go:TestWriteParityWalletCRUD` | `funlen`, `gocyclo` | Las mutaciones consecutivas se comparan contra estado compartido de ambas bases. |
| `tools/parity/quick_write_test.go:TestQuickIncomeAndExpenseParity` | `funlen`, `gocognit`, `gocyclo` | Ambos quick writes comparten setup y verifican filas persistidas en las dos bases. |
| `tools/parity/quick_write_test.go:assertQuickTransactionRows` | `gocyclo` | La aserción compara campos opcionales de dos filas persistidas por separado. |
| `tools/parity/transactions_write_test.go:TestTransactionWriteParityCRUD` | `funlen`, `gocyclo` | El CRUD comparte fixtures y compara cada respuesta/fila en las dos bases. |
| `tools/parity/transfers_concurrency_test.go:TestConcurrentCrossTransfersDoNotDeadlockOrLoseBalance` | `funlen`, `gocyclo` | Setup, concurrencia sincronizada y balances finales forman un solo invariante. |
| `tools/parity/transfers_write_test.go:TestTransferCreateParityOnMonolithRoute` | `funlen`, `gocognit`, `gocyclo` | Crear, repetir e inspeccionar balances cruzados integran un solo caso de paridad. |
| `tools/parity/write_role_privileges_test.go:TestWriteRoleHasOnlyRequiredTablePrivileges` | `funlen`, `gocognit`, `gocyclo` | La matriz completa se contrasta con una sola captura del catálogo PostgreSQL. |

El workflow anterior usaba `only-new-issues`, que ocultaba parte del baseline.
Se quitó ese filtro: CI ejecuta `golangci-lint run --timeout=5m` sin
`--new-from-rev`; la pasada local completa reportó cero issues.
