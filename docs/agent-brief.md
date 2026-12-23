# Agent brief

## Estado

- Fases 0, 1, 2 y 3a: completadas y commiteadas; categories, notifications y wallets usan el dispatcher compartido.
- Fase 3b, transactions: extraída a `internal/transactions`, `cmd/transactions` recableado y retirada de `internal/readapi`; `gofmt`, `go vet ./...` y `go test ./...` pasan localmente.
- Paridad monolito/serverless de transactions: 32 casos declarados en el harness; sin ejecución todavía. La línea base documenta 32/32 aprobados.

## Cola de trabajo

- [x] Q1. Commit de transactions, con gofmt, vet y tests en verde; brief actualizado.
- [ ] Q2. Ejecutar la paridad completa si `docker info` funciona; si no, registrar la limitación y seguir Q3 sin declarar paridad.
- [ ] Q3. Budgets (Fase 3c): extraer carga, período, tendencia y proyección de `budgetDetail` a funciones puras en `calc.go`, con tests de tabla.
- [ ] Q4. Dashboard (Fase 3d).
- [ ] Q5. Eliminar `internal/readapi`, mover claims y response a platform, borrar directorios vacíos; checkpoint con reporte completo.
- [ ] Q6. Polar (Fase 4); `idempotency.Execute` y `polar.Process` de 60 líneas o menos.
- [ ] Q7. Barreras (Fase 5): golangci, check-go-size, archtest y cobertura.
- [ ] Q8. Inventario y ADRs de Alcance 3: inventario de escrituras, ADR 0006 de transacciones/locks y ADR 0007 de paridad.
- [ ] Q9. Harness de paridad de escrituras listo; indicar los casos declarados no ejecutados si no hay Docker.
- [ ] Q10. Slice 1: categories create/update/delete, caracterización y commit.
- [ ] Q11. Slice 2: budgets y wallets, caracterización y commit.
- [ ] Q12. Slice 3: incomes y expenses con paridad exacta de balances, caracterización y concurrencia.
- [ ] Q13. Slice 4: transfers y quick-expense, locks deterministas, idempotencia y concurrencia.
- [ ] Q14. Terraform de Lambdas write con validate, IAM mínimo y throttling propuesto; sin apply.

Paridad real de escrituras permanece sin ejecutar hasta correr el harness contra el monolito y Go con bases aisladas reseteadas por caso.
