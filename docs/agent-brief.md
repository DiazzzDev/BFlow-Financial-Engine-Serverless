# Brief permanente de bflow-serverless

Léelo COMPLETO al empezar cada sesión, junto con docs/WIP-NOTES.md y docs/refactor-findings.md si existen. El plan estructural anterior se retiró al terminar esa fase; sigue las reglas de arquitectura de este brief. Tu contexto se puede cortar en cualquier momento: este archivo y el historial de git son tu memoria. Este archivo manda sobre cualquier versión corta anterior.

## Objetivo
Migrar TODO el producto del monolito ECS a Go/serverless, verificar en produccion que se ve igual y apagar ECS. Ningun endpoint ni job queda residiendo en el monolito. Todas las operaciones tienen ruta canonica `/api/v2/*`; rutas v1 compatibles se enrutan a los mismos handlers durante la migracion. El frontend habilita cada operacion v2 mediante su feature flag individual.
## Reglas inamovibles
1. Sin cambios de comportamiento salvo los listados en "Decisiones tomadas". Un bug encontrado se anota en docs/refactor-findings.md; se corrige solo si está autorizado aquí.
2. Todo cambio de comportamiento autorizado va en su propio commit, separado del refactor.
3. Sin dependencias nuevas salvo SDKs AWS para SES, S3, Textract, SQS/SNS y Cognito admin. Cada uso requiere un ADR corto que nombre modulo y operacion. Para FCM prefiere stdlib con OAuth2/crypto; si no basta, usa el modulo minimo y justificalo en el mismo ADR. No agregues otras dependencias.
4. Commits pequeños, uno por paso, solo en verde: gofmt -l vacío, go vet ./... y go test -count=1 ./...; la paridad se ejecuta localmente cuando aplique, fuera del gate CI de calidad interna.
5. Mueve y parte el código existente conservando su lógica; no reescribas desde cero.
6. No toques el monolito. No borres archivos que no sean tuyos (.github/modernize se ignora).
7. Convenciones: identificadores en inglés, slog, errores con %w, error siempre último retorno.
8. No dejes trabajo sin commitear al detenerte. Si el paso no está terminado y no está en verde, escribe docs/WIP-NOTES.md (qué existe, qué falta, qué comando falla) y detente.
9. Al terminar cada paso, actualiza la cola de este archivo en el mismo commit.
10. Cada slice replica el efecto observable del monolito. Efectos externos usan interfaces estrechas y fakes; si la entrega real no se puede probar, el codigo/contrato igual existe y la entrega queda NO VERIFICADO.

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
- Transferencias Q13: `abc67d1` replica `POST /api/v1/tranfers` sin key/auditoria; `37c9986` habilita idempotencia solo con Idempotency-Key. No existe `/api/v1/transfers`; Q18 define `/api/v2/transfers` y conserva el alias v1 con errata.
- Idempotencia Go: el dueño autoriza write de negocio y key en una transacción. La divergencia ocurre solo si falla guardar la key o en requests concurrentes con la misma key; las respuestas de éxito siguen iguales. Compartir key opaca, scope, hash SHA-256 del body crudo, TTL y status/body persistidos.
- HALF_UP negativo alineado con Java; money.ErrOutOfRange; defer pool.Close(); 401 UNAUTHORIZED sin claims (todo aplicado).
- Sin archivos de plantilla vacíos.
- Tope de concurrencia: solo PROPUESTO en docs/adr/0005; no tocar Terraform hasta que el dueño apruebe.
- Fin de período de un presupuesto: el monolito usa LocalDate.plusMonths (recorta al último día del mes: 31-ene + 1 mes = 28-feb). El Go anterior daba 3-mar: es un BUG de Go. AUTORIZADO corregir a la semántica del monolito, así: (1) commit de extracción que conserva el comportamiento anterior, con el caso marcado como divergencia conocida; (2) commit aparte que corrige y cambia la expectativa. Audita en el monolito (calculateEndDate y el cálculo de inicio del período vigente) TODOS los tipos de período: semanal, mensual, anual y los demás que existan, con casos de 29, 30 y 31, febrero bisiesto y diciembre→enero. Pon la aritmética de meses con recorte en platform/timex y úsala desde budgets y desde la salud de presupuestos del dashboard (hoy duplicada en readapi). Anota cuántos casos cambian de resultado.

## Decision del dueno: migracion total v2
- Migrar TODO el producto, endpoints y jobs observados del monolito a Go/serverless. Despues de comparar produccion y verificar equivalencia, apagar ECS; no queda monolito residual.
- Cada operacion tiene ruta canonica `/api/v2/*` y feature flag individual en frontend. Los alias v1 compatibles llegan a la misma Lambda/handler antes de apagar ECS.
- El dispatcher normaliza `/api/v1/` y `/api/v2/` al mismo RouteKey. Transferencias: canonica v2 `POST /api/v2/transfers`; alias v1 conserva la errata `POST /api/v1/tranfers`. No agregar `/api/v1/transfers`.
- Cookies emitidas por `/auth/session` usan Path del prefijo recibido (`/api/v1` o `/api/v2`); ADR Q18 documenta el contrato.
- Authorizer acepta audiences de Cognito web, mobile y bflow-mcp. Documentar nombres de variables de entorno, nunca sus valores.
- Q10 categories solo expone GET/POST porque son las operaciones del monolito; no inventar PUT/PATCH/DELETE. Q13 conserva quick-income/quick-expense. Decisiones historicas Q6a/Q13 de idempotencia siguen vigentes.

## Migracion total y efectos externos
- Toda operacion HTTP y job del frontend-api/monolito entra al plan; no existe categoria permanente "fuera del alcance".
- Usa SDKs AWS solo para SES (`github.com/aws/aws-sdk-go-v2/service/sesv2`), S3 (`.../service/s3`), Textract (`.../service/textract`), SQS (`.../service/sqs`), SNS (`.../service/sns`) y Cognito admin (`.../service/cognitoidentityprovider`). Cada modulo/operacion requiere ADR corto.
- Para FCM prefiere stdlib (OAuth2 y crypto); si no alcanza, permite solo el modulo minimo con justificacion ADR.
- SES, FCM, S3, Textract, SQS/SNS y Cognito admin se implementan con puertos estrechos, adapters y fakes. Replica plantillas, orden, retry e idempotencia del monolito. Si no se puede entregar a un servicio real con seguridad, codigo y contrato igual existen y la entrega real queda NO VERIFICADO.
- Lee codigo y tests del monolito como fuente de verdad; no inventes comportamiento y no modifiques el checkout monolito.
- Crea `bflow_go_rw` solo en `testdata/seed/00_roles.sql` para la DB aislada local. Terraform solo `validate`; nunca `apply`.
## BARRERAS (protegen datos reales; sin excepciones)
1. NUNCA te conectes con un rol de escritura a Supabase de producción ni a ninguna DB que no sea la aislada local (127.0.0.1:15432). BFLOW_POOLER_TEST_URL es solo lectura.
2. Sin deploy, sin terraform apply, sin rutas de escritura en el API Gateway real.
3. Cero secretos en código, logs o docs.
4. Una divergencia frente al monolito que no esté listada en "Decisiones tomadas" se anota y se pregunta.

## Historial cerrado (Q1-Q20)
- [x] Q1. Transactions commiteado, gofmt/vet/tests verdes.
- [x] Q2. Paridad aislada: lectura 32/32.
- [x] Q3. Budgets extraido y periodos corregidos; 9/19 vectores de calculo cambian, 0/32 paridad.
- [x] Q4. Dashboard extraido; 32/32 paridad.
- [x] Q5. Eliminado `internal/readapi`; claims/response movidos a platform.
- [x] Q4b. Runbook de lecturas/pooler; servicios remotos NO VERIFICADO.
- [x] Q6a. Idempotency.Execute modular y atomicidad autorizada probada.
- [x] Q8. Inventario de writes y ADRs 0006/0007.
- [x] Q9. Harness aislado; baseline 32/32, replay 1/1 y atomicidad 2/2.
- [x] Q10. Categories POST; 3/3 paridad.
- [x] Q11. Budgets/wallets; 18/18 paridad.
- [x] Q12. Incomes/expenses; 11/11 slice y 33/33 acumulado al corte.
- [x] Q13. Transfers/quick writes; 14/14 Q13 y 46/46 acumulado Q10-Q13; divergence keyed autorizada.
- [x] Q14. Terraform writes, grants minimos, 46/46 y validate; sin apply.
- [x] Q14b. Runbook writes; remoto NO VERIFICADO.
- [x] Q15. Limpieza idempotency; schedule disabled. Otras limpiezas pasan al inventario Q19.
- [x] Q16. Worker recurrente probado en DB aislada; schedule disabled. Q20 añade su correo SES de fallo; schedule permanece disabled.
- [x] Q17. Cutover plan historico; reemplazar por politica total en Q28.
- [x] Q18. `platform/apigw` comparte handlers v1/v2; Terraform duplica rutas implementadas; transfer v2 `/api/v2/transfers` y alias v1 con errata; ADR de cookie Path y tres Cognito audiences por nombres de variables. Al cerrar Q18 el mapa tenía 68 implementadas y 33 pendientes; ese conteo es histórico. Stage/AWS NO VERIFICADO.
- [x] Q19. `docs/alcance4-inventario.md`: snapshot original de 62 operaciones y 12 jobs pendientes, con tablas, efectos, esfuerzo/riesgo y orden recomendado auditados en Java. Ese conteo era el corte de Q19, no el estado actual.
- [x] Q20. Puertos/adapters/fakes SES (plantillas), FCM, S3 presigned y Cognito admin; retrofit de avisos en gastos normales, cambios/quick-expense y gasto recurrente. Paridad aislada de error SES 1/1; SES/FCM/S3/Cognito reales **NO VERIFICADO**. Income/quick-income y CRUD de budgets no tienen esos avisos en el monolito. DETENERSE y reportar.

## Cola activa (empieza siempre por el primer item sin marcar)
- [x] S. Correcciones Semgrep ya verificadas contra el repo, sin cambios repetidos: `docker run --rm -v <repo>:/src:ro -w /src semgrep/semgrep:1.184.0 semgrep scan --config auto --severity ERROR --error` inspeccionó 372 archivos tracked, ejecutó 237 reglas y reportó 0 hallazgos bloqueantes. Las excepciones Terraform siguen explicadas por recurso en `docs/security-exceptions.md`.
- [x] C. Limpieza del repo: se retiraron los inventarios y planes estructurales obsoletos (`docs/alcance3-inventario.md`, `docs/refactor-baseline.md`, `docs/refactor-plan.md`), se actualizaron las referencias activas a `alcance4` y se quitó la instrucción que apuntaba al plan eliminado. No modificar `.github/modernize`.
- [x] D. Devcontainer en `.devcontainer/`: Go 1.27.5; `mcr.microsoft.com/devcontainers/go:1-1.27-bookworm` no existe y se eligió `1.27-bookworm`, verificado con `docker manifest inspect`; golangci-lint 2.16.0 y Terraform 1.17.3. `.devcontainer/README.md` documenta SSO dentro del contenedor, sin montar credenciales del host, y aprobación del dueño para producción. Configuración y tag verificados; build interactivo de VS Code no verificado.
- [x] J. Modelo J1–J5 completo: ADR-0011 clasifica los 11 jobs; J2 tiene tope/deadline en el commit separado `113dc96`; J3 comparte ShedLock y probó ambas direcciones en Docker para `recurringTransactions` e `idempotencyCleanup`; `job-ownership.md`, `cutover-plan.md` y `job-fanout-design.md` existen; commits `2ff3042`, `113dc96`, `fb37108`. EventBridge sigue `DISABLED`. Falta migrar nueve jobs: `rateLimitBucketCleanup`, `accountHardDeletion`, `gmailOAuthStateCleanup`, `gmailAutoSync`, `walletInvitationCleanup`, `storedFileCleanup`, `flagOverdueSubscriptions`, `sendRenewalReminders` y `reconcilePendingSubscriptions`; se asignan a Q-C/Q23/Q25/Q26. Semántica confirmada leyendo V44 y `SchedulingErrorConfiguration.java`: columnas `name`, `lock_until`, `locked_at`, `locked_by`, `usingDbTime()` y `defaultLockAtMostFor=PT1H`.
- [x] M. Código y CI existentes: copias exactas V1–V46 más V47 (recordatorios por usuario) y V48 (fan-out auto-sync Gmail), ambas serverless-only; workflow valida/aplica en PostgreSQL 16 y comprueba grants. Falta el handoff operativo: congelar migraciones del monolito, desactivar Flyway al arrancar ECS, comprobar historial/checksums y configurar el principal de migración y approvals por ambiente. No ejecutar migraciones remotas. Los identificadores M1–M7 no están definidos en este repo.
- [x] Q7. La evidencia ya existe: `go-quality.yml` ejecuta gofmt, tests con `coverage.out`, vet, límites de tamaño, golangci-lint fmt/run v2.16.0 y govulncheck; `go test ./...` incluye `internal/archtest`; integración usa PostgreSQL 16. No hay umbral mínimo de cobertura configurado. Gates locales se reejecutan por slice.
- [x] R. Reconciliación del corte: `GET /api/v1/tranfers/{id}` estaba marcado como implementado sin handler ni mapping Terraform; se corrigió a pendiente. El mapa verificado antes de Q-A queda en 68/101 operaciones. No crear ni empujar `main`; la rama la crea el dueño. En ese corte había 14 jobs: 4 implementados y 10 pendientes. S/C ya estaban cerrados; D/J/M/Q7 y M operativo se detallan arriba.
- [x] Q-A. Ocho operaciones cerradas: planes GET (2), transferencias GET lista general y por wallet (2), auth sync (1), upload directo de recibo (1), descarga de archivo (1) e importación CSV (1). Siete rutas nuevas pasan a implementadas; auth sync ya lo estaba. Paridad Docker contra monolito y filas PostgreSQL pasó para las ocho: `plan_list`, `plan_detail`, `transfer_list`, `transfer_wallet_list`, `TestAuthSyncMatchesMonolith`, `TestDirectReceiptUploadMatchesMonolith`, `stored_file_download` y `TestCSVImportMatchesMonolith`. Estado posterior: 75/101 implementadas, 26 pendientes. AWS/Cognito/S3/SQS reales siguen NO VERIFICADO.
- [x] Q-B. Las 9 operaciones de recurrentes están en `internal/recurringcrud` y `cmd/recurring-crud`, separadas del worker. Se compararon las respuestas HTTP y filas PostgreSQL contra el monolito real en Docker; pasaron las nueve rutas, autorización y cambios de estado/fecha. `ControllerRecurring` no declara ShedLock; el worker separado conserva `recurringTransactions` mediante `platform/joblock`. No hay movimientos ni cambios de balance en este CRUD. `go test ./...`, el test de paridad Q-B, `go vet`, golangci-lint 2.16.0, archtest, Terraform validate y Semgrep pasaron. Estado posterior: 84/101 implementadas, 17 pendientes. AWS/stage y cutover siguen NO VERIFICADO.
- [x] J. Modelo J1–J5 cerrado según ADR-0011, pruebas de interoperabilidad y commits indicados arriba. Los jobs posteriores conservan los nombres ShedLock del monolito; cada schedule continúa `DISABLED` hasta el corte del dueño.
- [x] Q-C. `cmd/maintenance` implementa expiración set-based de invitaciones y limpieza de objetos/filas de `stored_files` solo cuando no hay referencias desde expenses, incomes o receipt_uploads; añade auditoría por archivo y mantiene ambas schedules EventBridge `DISABLED`. Paridad ejecutada en Docker con los beans reales del monolito, PostgreSQL aislado y S3 stub; invitaciones y archivos no referenciados coinciden. Divergencia ordenada y documentada: Go conserva un archivo PENDING viejo si está referenciado y escribe audit records; el monolito borra ese PENDING y carece de esa auditoría. `rateLimitBucketCleanup` no se migra y se retira en el corte de ECS; ADR-0003 compara Cloudflare por IP/ruta, throttling de API Gateway por ruta y contador PostgreSQL por usuario sin elegir sustituto. API Gateway no replica cuota individual. Stage/AWS NO VERIFICADO.
- [x] Q23. Cinco operaciones de suscripción implementadas con Polar; Q6b separa el repositorio del webhook y acepta el path canónico v2. Paridad Docker contra monolito real: cinco rutas, webhook firmado v2 Go/v1 monolito con redelivery idempotente, y los tres beans de job; DB y notificaciones comparadas. Wompi retirado. Los jobs usan `flagOverdueSubscriptions`, `sendRenewalReminders`, `reconcilePendingSubscriptions`; sus tres schedules EventBridge quedan `DISABLED`. Migración V47 añade estado idempotente del fan-out por usuario; concurrency SQS 5, DLQ tras 5 recibos. Polar/SES/FCM/SQS reales y AWS/stage NO VERIFICADO. El intento extra de ejecutar toda la paridad `tools/parity` con SES exitoso queda NO VERIFICADO por el fixture Q20 anotado en `refactor-findings.md`; el gate CI de unit tests pasa. Resultado: 89/101 operaciones (12 pendientes); 9/14 jobs implementados, 4 pendientes y 1 retiro propuesto.
- [x] Q24. Storage 3/3 implementado; su descarga y `POST /api/v2/import/csv` pasaron paridad aislada en Q-A. Entrega real de S3 y AWS sigue NO VERIFICADO.
- [~] Q25 (reconciliado): las seis rutas Gmail están implementadas; las pruebas Docker cubren las respuestas desconectadas y el estado OAuth. Auto-sync, limpieza OAuth y consumidor de importación existen con locks/nombres correctos y tests con fakes. Las ejecuciones de cuenta conectada e importación hasta transacción están **implementadas, sin paridad**. KMS fake coincide con el contrato del monolito; descifrar un token existente con la clave real sigue **NO VERIFICADO**. Evidencia: `internal/gmail/{handler.go,auto_sync_worker.go,jobs.go,import_worker.go,token_cipher.go}`, `cmd/gmail-jobs`, `cmd/gmail-import`, V48 y `tools/parity/gmail_integration_test.go`. Las seis rutas tienen caso Docker; los trabajos con proveedor externo no se cuentan como paridad ejecutada. EventBridge permanece `DISABLED`.
- [x] Q26. Implementadas las cinco rutas de Users y el job definitivo `accountHardDeletion`; pruebas locales con PostgreSQL desechable y fakes pasan: periodo exacto 30 días/DST, días 29/30/31, reintentos tras fallos parciales, idempotencia, dry-run por defecto y destinatario/plantilla EN/ES. Orden confirmado en monolito y Go: mutaciones DB, S3, Cognito, borrado final de usuario/commit. `ACCOUNT_HARD_DELETION_ENABLED=false` por defecto es interruptor de emergencia. Las cinco rutas y schedule permanecen `DISABLED`; excepciones Q26 documentadas porque la ejecución real y paridad HTTP no se hicieron. AWS **NO VERIFICADO**.
- [x] Q-D. `scripts/check_endpoint_map.py` compara el mapa con rutas Go, Terraform v1/v2, casos de paridad y excepciones justificadas. El checker informa 101 operaciones con rutas/código en ambos backends; 96 casos estáticos, 92 marcados ejecutados en Docker, cuatro parciales y nueve excepciones documentadas (cuatro auth parciales y cinco Q26 sin caso HTTP). CI no puede certificar que la paridad Docker se haya ejecutado en su último run.
- [x] E. E1 inventaría los siete correos reales; E3 ofrece preview sintético y pruebas de texto estático; E4 conserva la semántica del monolito ante rechazo SES (la operación financiera/notificación persiste). Identidad SES, sandbox y entrega real **NO VERIFICADO**.
- [x] Q27. `tools/compare` es de solo lectura: usa dos URLs y token temporal por variables de entorno, GET de rutas del mapa, fixtures para paths parametrizados y no imprime cuerpos ni credenciales. Stage **NO VERIFICADO**.
- [x] Q28. `docs/go-live.md` ordena protección de `main`, gates, handoff DB, despliegue stage, dependencias verificables, comparación, ownership de jobs, cambio de tráfico y apagado ECS; cada paso incluye resultado, verificación y reversa. Es un runbook, no evidencia de ejecución. Cloudflare y stage/AWS **NO VERIFICADO**.
- [x] Q21 (rollup reconciliado): las rutas GET de planes, lecturas de transferencias incluida `GET /api/v2/transfers/{id}`, storage e importación CSV tienen código, Terraform v1/v2 y caso ejecutado. Evidencia de detalle de transferencia y owner check: `internal/transfers/read_handler.go`, `terraform/main.tf`, `internal/parity/read_api_integration_test.go`. Resultado global se deriva del mapa y checker: 92/101 implementadas con paridad ejecutada; nueve excepciones explícitas.
- [x] Q22 (rollup reconciliado): authentication 5/5 implementada; `auth sync` tiene paridad Docker y cuatro operaciones quedan parciales por efectos Cognito exitosos. Users 5/5 implementadas con pruebas locales, en excepción Q26; Legal 1/1, Contact 1/1 e invitaciones wallet 11/11 tienen casos Docker. Cognito real, SES y FCM **NO VERIFICADO**. Evidencia: `internal/session/routes.go`, `internal/users`, `internal/parity`, `docs/v2-endpoint-map.json`.
- [x] K. Preparación k6 en `feature/loadtest`: `tools/loadtest` tiene smoke, read-load, compare e idempotency-replay; las escrituras requieren `TARGET_DB_IS_DISPOSABLE=yes`, read-load/compare requieren `LOADTEST_CONFIRM=yes` y host HTTPS execute-api, el límite es 20 VUs y la primera carga es baseline. CI prueba guards; `loadtest.yml` es manual y usa environments protegidos; `deploy.yml` corre smoke tras apply solo desde `main`. `docs/loadtest.md` y ADR-0003 describen cold start, Logs Insights y throttle. No se ejecutó k6 ni se accedió a AWS.

## Verificación del corte 2026-12-30

- `gofmt -l .`: salida vacía; `go vet ./...`: pasó; `go test -p 1 -count=1 ./...`: pasó; `go test -count=1 ./internal/archtest`: pasó.
- `bash scripts/check-go-size.sh`: pasó con siete advertencias: `internal/files/service.go` 260, `internal/platform/i18n/messages.go` 257, `internal/receipts/repository.go` 272, `internal/recurringcrud/repository.go` 296, `internal/transactions/write_handler.go` 259, `internal/wallets/invitations_repository.go` 295 y `internal/wallets/write_handler.go` 295 líneas. Ninguna supera el límite duro de 300; el bloqueo inicial de 309 líneas en `internal/platform/i18n/i18n.go` se resolvió separando el catálogo a `messages.go`.
- `golangci-lint fmt --diff` y `golangci-lint run --timeout=5m` sin filtro: pasaron; el lint completo terminó con 0 issues. CI ya no limita lint a `--new-from-rev`/`only-new-issues`. El informe inicial de 93 hallazgos está clasificado por linter y riesgo en `docs/lint-exceptions.md`; las excepciones que quedan son puntuales y justificadas.
- Integración: `internal/parity` completo y el caso SES de `tools/parity` pasaron contra el monolito real en Docker aislado. Se volvió a ejecutar con `-tags=integration` el test de autenticación: las cuatro rutas comparan rechazo/validación con el monolito; los éxitos Cognito siguen parciales. Q26 pasó en PostgreSQL local con fakes, incluyendo dry-run, fallos parciales y reintentos. Ninguna prueba llamó AWS.
- Terraform `fmt -check -recursive` y `init -backend=false` + `validate`: pasaron con archives ARM64 recompilados con Go 1.27.5.
- `scripts/check_endpoint_map.py`: 92 operaciones con paridad Docker ejecutada, 96 casos estáticos detectados, 4 parciales y 9 excepciones documentadas (4 auth parciales y 5 rutas Q26 sin caso HTTP). Las 101 operaciones tienen evidencia de implementación Go y rutas Terraform v1/v2. CI detecta el caso estático, pero no puede certificar que Docker se haya ejecutado en el último run.
- `scripts/check_lambda_config.py`: cruza nombres de variables de entorno/SSM leídas por 34 comandos Lambda con los nombres definidos por Terraform; pasa sin variables faltantes ni sobrantes y corre en CI.
- `terraform/terraform.tfvars.example` y `docs/stage-configuration.md` son la plantilla de inputs de Terraform y el inventario de GitHub Environments. No se añade `.env.example`: deploy de stage no carga `.env`, y los secretos runtime viven en SSM/Secrets Manager.
- Semgrep: `semgrep scan --config auto --severity ERROR --error` pasó con 237 reglas, 512 archivos rastreados y 0 hallazgos bloqueantes.
- G (Go 1.27): G2, gofmt y `go fix` no tienen commit propio; el cambio mecánico consta en el commit de adopción `27b5be0` (sin reescritura de historial). G5 usa métodos genéricos en `platform/jsonx`, pero no hay ahorro de líneas atribuible; no se cambió inicialización de campos embebidos porque ningún modelo lo permitía sin cambiar forma. G6 usa `goroutineleak.Track` en transferencias cruzadas, worker recurrente, lote de efectos, idempotencia, webhook Polar y borrado Q26. `internal/archtest` obliga JSON vía `platform/jsonx` y UUID de stdlib.
- CI/infrastructure: `terraform fmt`, `init -backend=false` y `validate` pasan con los 34 ZIP ARM64 construidos. Se corrigieron entradas de EventBridge que estaban en la raíz y no en `detail`, y variables Lambda definidas sin lector/no definidas (`LOG_LEVEL`, SES/FCM y los mapas de OCR). El mapa revisa rutas v1/v2; ARNs/nombres, referencias KMS/S3/SQS y dependencias de Terraform se inspeccionaron estáticamente; las 10 schedules permanecen `DISABLED`. El nombre/collision check real y acceso a SES/Cognito/S3/KMS requieren plan stage. La lista mínima efectiva del rol de despliegue no se puede confirmar sin AWS; `docs/pipeline-iam.md` añade las acciones candidatas, incluido `lambda:GetEventSourceMapping`.
- Ejecución real en stage/AWS, IAM/OIDC efectivo, secretos runtime, proveedores y corte de tráfico: **NO VERIFICADO**; requieren al dueño.
## Requisitos por slice
- Caracterizacion basada en codigo/tests del monolito: balance, validaciones/i18n, rollback, idempotencia, acceso y efectos externos aplicables.
- Concurrencia obligatoria para writes financieros y jobs con locks. Usa la DB aislada local.
- Paridad se declara ejecutada solo cuando el harness compara respuestas y filas contra el monolito. Si servicio externo real no se puede probar, compara filas `notifications`/`audit_records` y marca entrega real NO VERIFICADO.
- Cada Q/slice se commitea en verde; actualiza esta cola en el mismo commit.
## Paradas
Un chequeo en rojo que no resuelvas en dos intentos; una divergencia no autorizada; una accion que necesite credenciales o toque algo real; las paradas explicitas Q20, Q23 y Q28; y antes de agotar contexto (commit en verde o WIP-NOTES.md).
## Reporte en cada parada
Salida literal de `gofmt -l .`, `go vet ./...` y `go test -count=1 ./...`; paridad ejecutada vs linea base; tabla antes/despues (lineas de produccion, archivo mas grande, funcion mas larga, lineas de test); decisiones de comportamiento y commits; NO VERIFICADO. Para Q20/Q23/Q28 agrega cuantas operaciones y jobs quedan por estado implementada/pendiente.

## Corte histórico de cobertura comprobado (2026-12-28)

`docs/v2-endpoint-map.json` lista 101 operaciones lógicas, sin contar cada alias v1/v2 por separado: 84 implementadas y 17 pendientes tras Q-B. Las dos rutas de eliminación/cancelación de cuenta siguen pendientes porque Q26 las mantiene dentro de la migración total. Por método, quedan 9 GET, 2 DELETE, 4 POST y 2 PATCH pendientes; no quedan PUT pendientes.

El inventario registra 14 jobs: 4 implementados (limpieza de idempotencia, worker recurrente y workers OCR de solicitud/resultado) y 10 pendientes. El commit `6f0c925` completa el código de OCR y sus mappings de infraestructura; su ejecución en AWS no está verificada. Schedule recurrente e idempotency siguen DISABLED. Implementación en el mapa no implica paridad ni entrega externa verificada.

Snapshot previo a Q-A (2026-12-29): `develop` estaba en `b501249`, seis commits por delante de `origin/develop` (`8015bdb`) y limpio. El mapa de ese corte indicaba 69 implementadas y 32 pendientes. La reconciliación de Q-A encontró que el GET de detalle de transferencia se contaba sin handler ni mapping Terraform; por eso el baseline real baja a 68/101 (33 pendientes) antes de sumar Q-A. No se crea ni se empuja `main`; la rama la crea el dueño.

Q-A posterior al slice: 75/101 operaciones implementadas y 26 pendientes; las ocho operaciones del slice tienen paridad HTTP/DB aislada. El inventario de jobs queda en 4/14 implementados y 10 pendientes. J1–J5 ya está hecho; los nueve jobs fuera de los jobs existentes se asignan a Q-C/Q23/Q25/Q26. M contiene V1–V46 y validación PostgreSQL 16 en CI; ownership productivo sigue pendiente. D incluye los dos archivos de configuración, versiones alineadas y tag de imagen verificado; el build de VS Code no se comprobó. Q7 tiene gates CI y `coverage.out`, sin umbral mínimo configurado.

Q-B posterior al slice: 84/101 operaciones implementadas y 17 pendientes; paridad HTTP y filas DB de las nueve rutas pasó contra el monolito aislado. El inventario de jobs en ese corte era 4/14 implementados y 10 pendientes. `recurring-crud` no toma el lock de job porque el controlador Java no lo usa; `recurringTransactions` sigue reservado al worker con el lock compartido.

Q-C posterior al slice: el mapa HTTP permanece en 84/101 implementadas y 17 pendientes. Jobs: 6/14 implementados, 7 pendientes y retiro de `rateLimitBucketCleanup` propuesto. Los dos locks agregados en Q-C fueron probados contra el proveedor ShedLock real en Docker para `walletInvitationCleanup` y `storedFileCleanup`; no se habilitó ninguna schedule. La diferencia deliberada de `storedFileCleanup` (referencia en archivos PENDING y auditoría durable) queda evidenciada en el test aislado.

Q23 posterior al slice: 89/101 operaciones implementadas y 12 pendientes; cinco rutas de suscripción, Polar firmado y los tres jobs pasaron paridad aislada contra los servicios reales del monolito. Jobs: 9/14 implementados, 4 pendientes (hard delete, dos jobs Gmail y consumidor de importación) y retiro de `rateLimitBucketCleanup` propuesto. EventBridge sigue `DISABLED`; los proveedores reales y stage/AWS siguen NO VERIFICADO.

Los identificadores H0–H7 y M1–M7 no tienen definición ni estado asignable en este repo. La cola vigente usa Q1–Q28 y el mapa enumera operaciones HTTP; falta la fuente que relacione H/M con entregables concretos.
