# Brief permanente de bflow-serverless

Léelo COMPLETO al empezar cada sesión, junto con docs/WIP-NOTES.md (si existe), docs/refactor-plan.md y docs/refactor-findings.md. Tu contexto se puede cortar en cualquier momento: este archivo y el historial de git son tu memoria. Este archivo manda sobre cualquier versión corta anterior.

## Objetivo
1. Refactor estructural SIN cambios de comportamiento frente al monolito (Q3 a Q7).
2. Implementar el Alcance 3 (escrituras) en Go con paridad frente al monolito (Q8 a Q14).

## Reglas inamovibles
1. Sin cambios de comportamiento salvo los listados en "Decisiones tomadas". Un bug encontrado se anota en docs/refactor-findings.md; se corrige solo si está autorizado aquí.
2. Todo cambio de comportamiento autorizado va en su propio commit, separado del refactor.
3. Sin dependencias nuevas (solo stdlib y lo ya en go.mod).
4. Commits pequeños, uno por paso, solo en verde: gofmt -l vacío, go vet ./..., go test -count=1 ./... y paridad cuando aplique.
5. Mueve y parte el código existente conservando su lógica; no reescribas desde cero.
6. No toques el monolito. No borres archivos que no sean tuyos (.github/modernize se ignora).
7. Convenciones: identificadores en inglés, slog, errores con %w, error siempre último retorno.
8. No dejes trabajo sin commitear al detenerte. Si el paso no está terminado y no está en verde, escribe docs/WIP-NOTES.md (qué existe, qué falta, qué comando falla) y detente.
9. Al terminar cada paso, actualiza la cola de este archivo en el mismo commit.

## Límites medibles (producción; los tests están exentos pero ≤400 líneas)
- Archivo: objetivo ≤200 líneas, límite duro 300. Función: objetivo ≤40, límite duro 60. Complejidad ciclomática ≤12. Máximo 5 parámetros.
- Un archivo = una responsabilidad que se diga en una frase. Prohibidos helpers.go, utils.go, common.go, misc.go y paquetes util/common/shared.
- Un archivo de la plantilla existe solo si tiene contenido real.

## Arquitectura y dependencias
internal/platform/{apigw,httpx,i18n,money,paging,timex,pg,logging,secrets}: sin lógica de negocio. internal/authz. internal/<dominio>/: routes, handler (solo transporte), service (sin pgx ni aws-lambda-go), repository (único con SQL y pgx), dto, errors, calc solo si hay cálculos puros. cmd/<dominio>/main.go: solo wiring.
- Un dominio no importa a otro; si necesita datos ajenos, define una interfaz mínima propia. Lo que dos dominios comparten y es puro (por ejemplo aritmética de fechas) va en platform.
- platform no importa dominios. handler no importa pgx. cmd importa solo su dominio + platform + authz.
- SQL como const nombrada; solo se concatenan columnas de ORDER BY salidas de la whitelist.

## Decisiones tomadas (no vuelvas a preguntar)
- HALF_UP negativo alineado con Java; money.ErrOutOfRange; defer pool.Close(); 401 UNAUTHORIZED sin claims (todo aplicado).
- Sin archivos de plantilla vacíos.
- Tope de concurrencia: solo PROPUESTO en docs/adr/0005; no tocar Terraform hasta que el dueño apruebe.
- Fin de período de un presupuesto: el monolito usa LocalDate.plusMonths (recorta al último día del mes: 31-ene + 1 mes = 28-feb). El Go anterior daba 3-mar: es un BUG de Go. AUTORIZADO corregir a la semántica del monolito, así: (1) commit de extracción que conserva el comportamiento anterior, con el caso marcado como divergencia conocida; (2) commit aparte que corrige y cambia la expectativa. Audita en el monolito (calculateEndDate y el cálculo de inicio del período vigente) TODOS los tipos de período: semanal, mensual, anual y los demás que existan, con casos de 29, 30 y 31, febrero bisiesto y diciembre→enero. Pon la aritmética de meses con recorte en platform/timex y úsala desde budgets y desde la salud de presupuestos del dashboard (hoy duplicada en readapi). Anota cuántos casos cambian de resultado.

## Alcance 3: autorizaciones (modo ejecutar de corrido, sin esperar aprobación de diseño)
- Decide diseño, nombres y estructura siguiendo este brief. Escribe código, tests, ADRs y Terraform (solo "terraform validate"; NUNCA apply).
- Crea el rol bflow_go_rw SOLO en testdata/seed/00_roles.sql de la DB aislada local.
- Divide por Lambda: escrituras en cmd/<dominio>-write con rol de escritura; lecturas siguen con el rol read-only.
- Efectos externos (SES, Firebase, SQS, Gmail): NO los implementes. Replica solo lo que el monolito escribe en la DB y anota cada efecto omitido en docs/alcance3-pendientes.md.
- Fuera del Alcance 3: auth/usuarios, suscripciones y pagos, Gmail, recibos/OCR, archivos, invitaciones y tareas programadas. Si dudas, déjalo fuera y anótalo (mira docs/inventory.md).

## BARRERAS (protegen datos reales; sin excepciones)
1. NUNCA te conectes con un rol de escritura a Supabase de producción ni a ninguna DB que no sea la aislada local (127.0.0.1:15432). BFLOW_POOLER_TEST_URL es solo lectura.
2. Sin deploy, sin terraform apply, sin rutas de escritura en el API Gateway real.
3. Cero secretos en código, logs o docs.
4. Una divergencia frente al monolito que no esté listada en "Decisiones tomadas" se anota y se pregunta.

## Cola de trabajo (empieza siempre por el primer ítem sin marcar)
- [x] Q1. Commit de transactions en verde.
- [x] Q2. Paridad completa ejecutada en Compose aislado: 32/32 contra los 32 de la línea base.
- [x] Q3. Budgets complete. Extraction: 8be85b3; separate behavior fix applies clipped MONTHLY/YEARLY date arithmetic via platform/timex. Audit: 9/19 vectors differ from legacy Go; 0/32 read parity responses changed. See docs/refactor-findings.md.
- [x] Q4. Dashboard extracted to internal/dashboard; cmd/dashboard recabled; dashboard routes removed from readapi. Compose parity passed 32/32 against baseline with zero changed responses.
- [x] Q5. Removed internal/readapi; moved claims and response to internal/platform; deleted empty internal/db, internal/logging, and internal/secrets. Q5 checkpoint report completed.
- [ ] Q6. Polar (payload, resolver, transitions puras con tests de tabla, repository, service ≤150 líneas); idempotency.Execute y polar.Process ≤60 líneas.
- [ ] Q7. Barreras: .golangci.yml (funlen, gocyclo, gocognit, revive error-return, depguard), scripts/check-go-size.sh en CI, internal/archtest con go/parser, cobertura ≥80% en money, paging, i18n, calc.go y transitions.
- [ ] Q8. Inventario y diseño: docs/alcance3-inventario.md (por endpoint de escritura de wallets, transactions —gastos, ingresos, transferencias, quick-expense—, budgets y categories: ruta, tablas, locks y orden, idempotencia, efectos secundarios, riesgo; léelo del código del monolito), docs/adr/0006-write-path.md (WithTx con pgx, orden determinista de locks por UUID, reutilización de internal/idempotency) y docs/adr/0007-write-parity.md (mismo seed → misma petición al monolito y a Go sobre bases reseteadas entre casos → comparar respuesta y filas afectadas).
- [ ] Q9. Harness de paridad de escrituras en tools/parity según el ADR 0007; ejecútalo con Docker (ya funciona).
- [ ] Q10. Slice 1: categories (create/update/delete).
- [ ] Q11. Slice 2: budgets y wallets (create/update/delete/estado/miembros).
- [ ] Q12. Slice 3: incomes y expenses; balances exactos como el monolito.
- [ ] Q13. Slice 4: transferencias y quick-expense; locks en orden determinista, idempotencia y tests de concurrencia con goroutines contra la DB local.
- [ ] Q14. Terraform de las Lambdas de escritura (validate), IAM mínimo y throttling propuesto.

## Requisito por slice del Alcance 3
- Tests de caracterización escritos desde el CÓDIGO del monolito (invariantes de balance, validaciones, mensajes i18n, rollback, replay idempotente, acceso denegado).
- Tests de concurrencia en los slices 3 y 4 (dos transferencias cruzadas simultáneas no se bloquean entre sí ni pierden saldo).
- Un slice está terminado solo con el harness de paridad de escrituras EJECUTADO en verde. Si no pudo ejecutarse, queda "implementado, sin paridad".

## Paradas (únicas)
Un chequeo en rojo que no resuelvas en dos intentos; una divergencia no autorizada; algo que necesite credenciales o tocar algo real; Q5 (checkpoint); Q8 terminado solo si algo del diseño choca con una barrera; Q14; y antes de agotar tu contexto (commit en verde o WIP-NOTES.md).

## Reporte en cada parada
Salida literal de gofmt -l, go vet ./... y go test -count=1 ./...; paridad ejecutada vs. línea base; tabla antes/después (líneas de producción, archivo más grande, función más larga, líneas de test); casos cuyo resultado cambió por decisiones autorizadas; NO VERIFICADO.
