# Harness de paridad HTTP

**Estado:** harness aislado creado y ejecutado; Flyway, fixtures, OpenAPI
dinámico y binding real de parámetros verificados. No declarar paridad hasta
ejecutar las comparaciones Go/monolito de todas las rutas.

## Seguridad y alcance

- El Compose dedicado es
  [`tools/monolith-isolated/compose.yml`](../tools/monolith-isolated/compose.yml);
  sus instrucciones están en
  [`tools/monolith-isolated/README.md`](../tools/monolith-isolated/README.md).
  No usar `BFlow-Backend/docker-compose.yml`: carga `.env.local`, fija nombres
  globales, publica Postgres en 5432 y conserva un volumen de DB.
- No se leen ni montan `.env`/`.env.local`; el código del monolito se monta
  read-only y se copia a un directorio temporal excluyendo `.env*`, `.git` y
  `target`. Solo el contenedor one-shot de compilación descarga dependencias
  Maven. El runtime del monolito, Postgres y JWKS están en una red Docker
  `internal:true`; solo el HTTP del monolito se publica en
  `127.0.0.1:18080` mediante un proxy fijo. Postgres no publica ningún puerto
  ni usa volumen de datos.
- El monolito aplica sus propias migraciones Flyway al arrancar. Go no ejecuta
  Flyway ni se modifican archivos del monolito.
- Las credenciales y los valores AWS/Wompi del harness son dummy y AWS metadata
  está deshabilitado. El runtime está en una red interna sin salida de red; los
  workers AWS pueden registrar intentos fallidos de DNS, pero no pueden acceder
  a servicios externos. Las tareas programadas solo ven la DB desechable.
- El fixture contiene datos sintéticos. IDs usados como wallet inexistente o
  borrada no tienen fila; el monolito hace hard-delete y no tiene soft-delete
  vigente para wallet. `WalletRole` solo admite `OWNER` y `MEMBER`.
- La privada RSA de prueba reside en
  `tools/monolith-isolated/generated/private.pem` (gitignored); no
  imprimirla, adjuntarla, incluirla en logs ni en artifacts. El generador
  produce en el mismo directorio el JWKS público usado por Compose. Los tests
  firman access tokens en memoria.
- Los claims del token local satisfacen `CognitoJwtConfig`: issuer,
  timestamps JWT válidos, `token_use=access` y `sub` que coincide con
  `users.cognito_sub`. El monolito no valida `client_id`; API Gateway valida su
  configuración de issuer/audience.

## Ejecución

Desde PowerShell, en la raíz de `bflow-serverless`:

1. Generar la clave RSA/JWKS efímera de test y levantar el monolito aislado:

   ```powershell
   docker run --rm -v "${PWD}:/work" -w /work node:22-bookworm node tools/monolith-isolated/generate-test-jwks.js
   docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated up -d edge
   docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated ps
   ```

2. Exportar el OpenAPI agrupado que declara el monolito:

   ```powershell
   New-Item -ItemType Directory -Force tools/monolith-isolated/out
   Invoke-WebRequest -UseBasicParsing http://127.0.0.1:18080/v3/api-docs/frontend-api -OutFile tools/monolith-isolated/out/frontend-api.json
   ```

3. Ejecutar los tests Go en la misma red privada y contra esa DB. El servicio
   `parity-fixtures` aplica automáticamente el seed idempotente después de
   que Flyway termina:

   ```powershell
   docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated --profile parity run --rm parity-test
   ```

4. Parar y retirar los contenedores y la red al terminar:

   ```powershell
   docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated down
   ```

## Binding HTTP confirmado

El OpenAPI generado modela los argumentos de Spring `Pageable` como un
parámetro requerido llamado `pageable` de tipo objeto. La petición HTTP real
usa los parámetros estándar `page`, `size` y `sort`. Se verificó contra el
monolito con las fixtures: `GET /api/v1/wallets?page=0&size=1` responde 200
con un elemento y `totalElements=1`; `GET
/api/v1/transactions?type=INCOME&page=0&size=1` responde 200 con un ingreso y
`totalElements=1`.

El OpenAPI también modela `BudgetSearchRequest` como un parámetro de query
requerido `filter` de tipo objeto. El controlador recibe el DTO directamente
como model attribute; Spring enlaza sus propiedades como parámetros
individuales (`query`, `walletId`, `categoryId`, `scope`, `period`, `status`).
La petición
`GET /api/v1/budgets?query=Parity&page=0&size=1` se verificó con 200, un
resultado en la página y `totalElements=2`. El ejemplo Java del controlador
usa `name=food`, pero el DTO define `query`; ese ejemplo está desactualizado.
Estas son divergencias de documentación OpenAPI/controlador, no cambios de
contrato runtime. El port Go debe aceptar la forma HTTP real y sus filtros.

## Criterio de comparación

Enviar exactamente el mismo método, path, query y access token al monolito y
al handler Go. Comparar JSON recursivamente campo por campo. Solo se ignora
`timestamp` raíz del envelope, que se genera en cada petición. Los campos
`Instant` se comparan como strings JSON exactos; el serializador Go conserva
la precisión de Jackson (0/3/6/9 dígitos fraccionarios), incluidos ceros
finales. No registrar JWT, privada, URLs de DB ni datos de usuario.

Ejecutar cada ruta incluida y los negativos: usuario ajeno a la wallet, wallet
inexistente, wallet borrada/no presente, budget ajeno/inexistente y usuarios
inactivos donde el monolito los rechaza. Reportar rutas, status HTTP, primer
campo divergente y resultado.

## Estado de verificación

- Compose, builds runtime-only y aislamiento: validados localmente. El único
  servicio con egress se usa para descargar dependencias Maven; el monolito,
  Postgres y JWKS se ejecutan sin egress.
- Spring inició correctamente, Flyway terminó y el health check OpenAPI pasó.
- Las fixtures sintéticas se aplicaron a la DB desechable: cinco usuarios,
  dos wallets, una expense y un income verificados.
- `out/frontend-api.json` se generó desde `/v3/api-docs/frontend-api`; contiene
  86 paths y 43 operaciones GET. Los 20 paths GET solicitados están presentes.
- El test de integración confirma que el JWKS local y el monolito aceptan un
  access token sintético y responden `200` a `GET /api/v1/categories`.
- También verifica binding de `page`/`size`, filtro directo `query` de
  budgets y `type` en transacciones, contra los datos semilla.
- El test de integración ejecuta la misma petición HTTP contra Spring y el
  handler Go para las 20 rutas: cuatro de dashboard, seis de wallets, dos de
  transacciones, cinco de budgets, una de catálogo y dos de notificaciones. Se
  incluyen variaciones de filtros/paginación y denegaciones para wallet ajena,
  inexistente, budget ajeno/inexistente y cuenta suspendida. JSON se compara
  recursivamente salvo el campo `timestamp` raíz del envelope, que ambos
  procesos generan al responder.
- Comparación ejecutada localmente sobre Compose aislado. Se detectó y corrigió
  que `GET /budgets` usa el mapper de metadatos JPA: `spent`, `remaining` y
  `percentage` son `null` y `status` es el estado persistido; el cálculo se
  reserva para status/detail y budgets por wallet. Las 20 rutas positivas y los
  negativos del fixture pasan.
- No se modificó el monolito. Los mensajes de autenticación rechazados por
  API Gateway y la forma real de sus respuestas no pueden compararse en este
  handler local y siguen pendientes de stage.
