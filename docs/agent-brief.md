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
- Q10 categories se limita a POST /api/v1/categories, igual que el monolito; no agregar PUT, PATCH ni DELETE.
- Q13 incluye quick-income y quick-expense.
- Transferencias Q13, opción B autorizada en dos commits: `abc67d1` conserva la paridad del monolito en `POST /api/v1/tranfers`, sin idempotencia ni auditoría; el commit separado de divergencia habilita idempotencia solo si viene `Idempotency-Key`, reutilizando el contrato de las demás escrituras. Sin header no cambia el comportamiento de `abc67d1`; no agregar `/api/v1/transfers`. Fuente: `../BFlow-Backend/src/main/java/bflow/tranfers/ControllerTransfer.java:34`, `common/idempotency/filter/IdempotencyFilter.java:28-30,52-57`, `common/audit/filter/AuditFilter.java:35-37,60-65`.
- Idempotencia Go: el dueño autoriza write de negocio y key en una transacción. La divergencia ocurre solo si falla guardar la key o en requests concurrentes con la misma key; las respuestas de éxito siguen iguales. Compartir key opaca, scope, hash SHA-256 del body crudo, TTL y status/body persistidos.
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

## Cola de trabajo (empieza siempre por el primer item sin marcar)
- [x] Q1. Commit de transactions en verde.
- [x] Q2. Paridad completa ejecutada en Compose aislado: 32/32 contra los 32 de la linea base.
- [x] Q3. Budgets: 8be85b3 extraccion; b4b4755 correccion semantica de periodos. Auditoria: 9/19 vectores difieren del Go anterior; 0/32 respuestas de paridad cambiaron.
- [x] Q4. Dashboard extraido; 32/32 paridad.
- [x] Q5. Eliminado internal/readapi; claims y response movidos a platform; directorios vacios eliminados.
- [x] Q4b. Runbook del stage de lecturas y script de medicion read-only del pooler en docs/deploy-reads.md y tools/perf/measure-pooler-readonly.ps1. Stage/AWS, Cognito, Cloudflare y medicion de produccion: NO VERIFICADO.
- [x] Q6a. Middleware.Execute reducido a 9 lineas; flujo separado por ejecucion/transaccion y adaptador PostgreSQL. Tests de tabla para primera ejecucion, replay identico, conflicto de payload y error a mitad. El commit separado de atomicidad aprobada agrega rollback, replay concurrente y comprobacion del contrato compartido.
- [x] Q8. Inventario y ADRs 0006/0007 desde BFlow-Backend; Q10 POST-only y atomicidad Go aprobada con contrato compartido documentado.
- [x] Q9. Harness Docker de dos bases aisladas en `tools/parity`; replay status/body comparado contra el monolito y contrato de idempotencia verificado. La corrida paso 32/32 lecturas base, 1/1 replay cruzado y 2/2 casos PostgreSQL de atomicidad.
- [x] Q10. Slice 1 categories: POST create solamente; Lambda `cmd/categories-write` separada de GET; 3/3 casos ejecutados contra el monolito (create, nombre vacio, enum invalido).
- [x] Q11. Slice 2 budgets y wallets: create/update/delete y miembros; incluye PUT opening-balance y default (auditados en el inventario del monolito). El estado de budget solo tiene GET. Paridad ejecutada: 18/18 escrituras (budgets 5, wallets 12, miembros 1), incluyendo auditoría de respuestas fallidas; además, línea base de lectura 32/32. gofmt, vet y test en verde. Docker ejecuta paquetes en serie para aislar las bases compartidas.
- [x] Q12. Slice 3 incomes y expenses (create/update/delete), balances, recurrencias, validaciones, acceso denegado, rollback de alerta y auditoría caracterizados desde el monolito. Paridad Docker: 11/11 casos de escritura; test concurrente local de income+expense en wallet compartida conserva el saldo. Chequeos verdes: gofmt, vet y go test -count=1 ./.... Harness completo: 32/32 lecturas y 33/33 casos de escritura; además, replay 1/1, atomicidad PostgreSQL 2/2 y concurrencia Q12 verde. La primera corrida completa encontró 429 por acumulación del rate limiter en memoria entre ejecuciones; reinicié solo los servicios aislados y la corrida completa posterior pasó. No se alteró el monolito.
- [x] Q13. Slice 4: transfers, quick-expense y quick-income. Quick writes 8/8; transfers en ruta real 5/5, rollback 1/1, idempotencia keyed (replay, conflicto, concurrencia) verde y sin-key par contra el monolito. Divergencia autorizada en commit separado: key habilita idempotencia Go en `/tranfers`; sin key no cambia el comportamiento. Concurrencia cruzada conserva balances.
- [x] Q14. Terraform para seis Lambdas de escritura y sus rutas autenticadas, IAM por Lambda limitado a logs y su parámetro SSM, throttling propuesto de 5 solicitudes/segundo y burst 10; `docs/sql/bflow_go_rw.sql` concede solo los privilegios requeridos por SQL ejecutado. Paridad ejecutada con `bflow_go_rw`: 46/46 casos de escritura, grants exactos y sin permisos de secuencia. `terraform validate` verde; sin apply.
- [x] Q14b. Runbook `docs/deploy-writes.md` con creación y SQL revisado del rol, nombres SSM sin valores, comandos de build/validate/plan/apply para stage, orden de canary categories→budgets→wallets→incomes→expenses→tranfers y reversión por ruta. AWS, Supabase y mecanismo/IDs de Cloudflare: NO VERIFICADO.
- [x] Q15. `cmd/maintenance` implementa la limpieza de claves vencidas observada en `IdempotencyCleanupTask`/`RepositoryIdempotency` (cada 4 horas; `expiresAt < now`) con el rol limitado; test PostgreSQL local borra la vencida y conserva la válida. Terraform agrega EventBridge Scheduler `cron(0 0/4 * * ? *)`, Lambda/rol mínimos, schedule DISABLED; `terraform validate` verde, sin plan/apply. Otras limpiezas de invitaciones, auth, Gmail, archivos y suscripciones quedan documentadas como fuera de alcance.
- [x] Q16. `cmd/recurring` replica RecurringScheduler cada 5 minutos; lock por fila, revalidacion, movimiento + avance en la misma transaccion, fallos separados y pausa al tercer intento. `platform/timex` aplica recorte mensual/anual. Tests PostgreSQL aislados con `bflow_go_rw`: ingreso/gasto, balance, concurrencia, cuenta inactiva, rollback por fallo al avanzar y pausa; suite green. Terraform schedule DISABLED y `terraform validate` green. SES omitido y documentado; ECS, AWS y produccion: NO VERIFICADO.
- [x] Q17. `docs/cutover-plan.md` documenta puertas de salida, paro de schedulers/ECS, habilitacion de schedules, enrutado, verificacion y reversa, separando tareas del dueño y agente. No ejecutado; rutas Cloudflare, ECS y endpoints excluidos: NO VERIFICADO.
- [ ] Q6b (DIFERIDO). Polar: payload, resolver, transitions puras, repository y service <=150; Process <=60.
- [ ] Q7 (DIFERIDO). Barreras golangci, check-go-size, archtest y cobertura.

## Requisito por slice del Alcance 3
- Tests de caracterización escritos desde el CÓDIGO del monolito (invariantes de balance, validaciones, mensajes i18n, rollback, replay idempotente, acceso denegado).
- Tests de concurrencia en los slices 3 y 4 (dos transferencias cruzadas simultáneas no se bloquean entre sí ni pierden saldo).
- Un slice está terminado solo con el harness de paridad de escrituras EJECUTADO en verde. Si no pudo ejecutarse, queda "implementado, sin paridad".

## Paradas (únicas)
Un chequeo en rojo que no resuelvas en dos intentos; una divergencia no autorizada; algo que necesite credenciales o tocar algo real; Q5 (checkpoint); Q8 terminado solo si algo del diseño choca con una barrera; Q17; y antes de agotar tu contexto (commit en verde o WIP-NOTES.md).

## Reporte en cada parada
Salida literal de gofmt -l, go vet ./... y go test -count=1 ./...; paridad ejecutada vs. línea base; tabla antes/después (líneas de producción, archivo más grande, función más larga, líneas de test); casos cuyo resultado cambió por decisiones autorizadas; NO VERIFICADO.
