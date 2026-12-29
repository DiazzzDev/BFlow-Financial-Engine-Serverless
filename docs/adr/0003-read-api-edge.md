# ADR-0003: Edge y agrupamiento de la API de lectura

- **Estado:** PROPUESTO (throttling sujeto a aprobación y prueba en stage)
- **Fecha:** 2026-12-16

## Decisión de agrupamiento

Para Alcance 2 se conservan seis Lambdas, una por dominio: `dashboard`,
`wallets`, `transactions`, `budgets`, `categories` y `notifications`. El usuario
confirmó `per_domain`; coincide con el ADR-0001 aceptado. No se agrupan
`wallets+transactions` ni `categories+notifications`: aislar sus permisos IAM,
despliegues y concurrencia pesa más que reducir el número de artefactos, y
Lambda no genera costo fijo por estar inactiva.

## API Gateway, Cognito y throttle

- API Gateway HTTP API con JWT authorizer Cognito nativo. Issuer/audience deben
  ser los mismos del monolito; API Gateway valida el token y Go consume claims,
  nunca valida ni renueva el JWT. Configurar como audience el app client web y
  el mobile.
- CognitoJwtConfig del monolito exige `token_use=access`. La documentación
  oficial de HTTP API indica que el authorizer valida `aud` o, cuando `aud` no
  existe, `client_id`; si ambos existen evalúa `aud`. También valida `iss`,
  firma y tiempos de validez. No documenta una validación de `token_use`; Go
  debe rechazar cualquier claim `token_use` distinto de `access` después de la
  autorización del gateway.
- El monolito aplica `AUTHENTICATED_API`: Bucket4j capacity 100, refill greedy
  de 100 tokens cada 3 minutos. El bucket es en memoria por instancia de
  monolito y claveado por `user:<Cognito sub>`; si no hay JWT, cae a IP.
- **Propuesta:** configurar cada ruta GET con throttling de stage de
  `100 / 180 = 0.555556` solicitudes/segundo y burst 100. API Gateway documenta
  el token bucket como best-effort. La configuración de gateway es por ruta y
  compartida entre consumidores, no por usuario; no replica la cuota efectiva
  por usuario del monolito y puede limitar usuarios distintos entre sí. Esta
  divergencia requiere aprobación y prueba de carga antes de producción. El
  Terraform de Alcance 2 materializa esta propuesta en cada una de las 20 rutas
  GET; la configuración no se ha desplegado ni aprobado para producción.
- `rateLimitBucketCleanup` puede retirarse después del corte de ECS porque la
  API Go no conserva buckets Bucket4j por instancia; el ingreso pasa por las
  reglas de throttling del API Gateway. Esto conserva un límite best-effort
  agregado por ruta, no los 100 tokens independientes por usuario del monolito.
  Usuarios de rutas compartidas pueden competir por la misma cuota. Mantener el
  job del monolito hasta ese corte y no crear una schedule Go para esta limpieza.
- Se difiere rate limiting distribuido por usuario: requeriría estado
  compartido/otro servicio y añade alcance/costo. No se añade caché: las
  respuestas dependen de datos financieros del usuario y no existe en el
  monolito una política equivalente que se pueda conservar.

## CORS, auditoría e idioma

- CORS replica origins:
  `http://localhost:5173`, `http://localhost:5174`,
  `http://127.0.0.1:5173`, `http://127.0.0.1:5174`,
  `https://bflow-2why.onrender.com` y `https://www.bflow-studio.com`;
  credentials habilitado; métodos GET, POST, PUT, PATCH, DELETE, OPTIONS;
  headers Content-Type, Accept, Authorization, X-CSRF-TOKEN,
  Idempotency-Key; expone Set-Cookie. El alcance 2 enruta solo GET.
- `AuditFilter` solo persiste eventos para POST/PUT/PATCH/DELETE y rutas
  mutables, por lo que las lecturas no producen filas de auditoría. No se
  agrega auditoría de lectura.
- `LocaleConfig` usa `Accept-Language`, soporta inglés/español, y cae a español
  por defecto. Los mensajes de éxito y errores de dominio deben usar esa misma
  negociación. El mensaje de autenticación del entry point actual está
  codificado en inglés.

## Verificación pendiente

- No hay stage desplegado en este alcance; la semántica real de authorizer,
  respuestas de rechazo y CORS en API Gateway sigue **NO VERIFICADA** en una
  invocación.
- Terraform crea logs de Lambda y access logs de API Gateway con retención de
  siete días. La ingestión/retención efectiva y cualquier costo variable de
  logs no se han medido en AWS.
- **NO VERIFICADO:** forma de los JWT realmente emitidos por ambos app clients
  (si incluyen `aud`, `client_id` o ambos), y que los valores de audience del
  Terraform coinciden con los del monolito. Probar con ambos tipos de access
  token contra el harness de paridad y el authorizer de stage. La regla de
  selección de claim `aud`/`client_id` sí está confirmada en la
  [documentación AWS del JWT authorizer](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-jwt-authorizer.html).
- El API Gateway JWT authorizer nativo rechaza antes de invocar Lambda. La
  equivalencia de su cuerpo/status ante tokens inválidos, expirados o fallo de
  JWKS con `RestAuthenticationEntryPoint` (401 con envelope o 503) debe
  probarse en stage; si difiere, no se puede reparar desde un handler Go que no
  se ejecuta en esa rama.
- AWS describe el throttling de HTTP API como best-effort. La equivalencia de
  `rate=0.555556`, `burst=100`, el comportamiento de 429 y efecto de cuotas
  por región deben medirse/confirmarse antes de activar tráfico.
