# Línea base del refactor

Medida el 2026-12-20 desde el commit inicial `569bdf2` con
`scripts/metrics.sh`. Los archivos de test quedan fuera de los límites de
producción.

## Resultados

```text
Top 15 production Go files by lines:
  567 ./internal/readapi/budgets.go
  542 ./internal/readapi/wallets.go
  491 ./internal/readapi/handler.go
  480 ./internal/readapi/dashboard.go
  456 ./internal/readapi/transactions.go
  436 ./internal/polar/service.go
  226 ./internal/readapi/budget_detail.go
  174 ./internal/idempotency/middleware.go
  150 ./internal/authz/read.go
  127 ./internal/readapi/paging.go
   96 ./internal/polar/handler.go
   89 ./tools/parity/generate-test-jwks.go (herramienta eliminada; dato histórico)
   72 ./internal/db/pool.go
   62 ./cmd/subscription-webhooks/main.go
   59 ./internal/parity/token.go

Top 15 production Go functions by lines
(from `func` to the closing `}` at column 0):
  261 internal/readapi/transactions.go:110 listTransactions
  172 internal/readapi/budget_detail.go:10 budgetDetail
  102 internal/readapi/handler.go:45 Handle
   98 internal/readapi/wallets.go:402 walletInfo
   94 internal/readapi/handler.go:336 localizedMessage
   93 internal/idempotency/middleware.go:45 Execute
   86 internal/readapi/wallets.go:136 listWallets
   83 internal/polar/service.go:68 Process
   81 internal/readapi/dashboard.go:235 dashboardRecent
   67 internal/readapi/dashboard.go:109 dashboardBalance
   65 internal/readapi/budgets.go:179 listBudgets
   59 internal/polar/service.go:276 applySubscription
   59 internal/readapi/budgets.go:477 budgetRoute
   57 internal/readapi/dashboard.go:177 dashboardAverages
   56 internal/readapi/budgets.go:299 budgetSummary

Test files: 14
Test/benchmark/example functions: 20
Read API parity cases: 32 passed / 32 declared

Lambda ZIP sizes (Linux ARM64 bootstrap; bytes):
  dashboard.zip:             13,203,697
  wallets.zip:               13,203,723
  transactions.zip:          13,203,700
  budgets.zip:                13,203,725
  categories.zip:             13,203,739
  notifications.zip:          13,203,695
  subscription-webhooks.zip:  12,903,519
```

Los ZIP se generaron desde el procedimiento “Build Lambda archives” de
`README.md`; `dist/` es local e ignorado. Para regenerar los datos de líneas,
funciones y tests, ejecutar `bash scripts/metrics.sh`; para regenerar los
archives, seguir el mismo procedimiento de build. En Windows, ejecutar las
métricas con el contenedor Go que ya usa el repositorio:

```powershell
docker run --rm -v "${PWD}:/src" -w /src golang:1.26 bash scripts/metrics.sh
```

## Verificación de la línea base

- `gofmt -l` sobre todos los `.go`: sin salida.
- `go vet ./...`: correcto.
- `go test -count=1 ./...`: correcto con Postgres y PgBouncer locales.
- Harness aislado monolito/Go: 32 casos correctos; incluye las 20 rutas y
  escenarios negativos/variantes declarados.

`frontend-api.json` no es consumido por tests según la búsqueda de referencias;
se conserva en `tools/monolith-isolated/out/`, que ahora está ignorado. No se
movió ni borró. `.github/modernize/` también queda ignorado y preservado; su
contenido local no entra en commits.
