# ADR-0003: Edge y agrupamiento de la API de lectura

- **Estado:** agrupamiento aceptado; reemplazo de rate limit pendiente de decisión del dueño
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
- El Terraform actual contiene valores propuestos de throttle por ruta (`GET`
  0.555556/segundo con burst 100; rutas de escritura 5/segundo con burst 10).
  No se cambia aquí la configuración ni se toma una decisión de sustitución.
  API Gateway describe esos límites como objetivos best-effort. Se comparten
  por ruta, no por usuario, y por eso no igualan el bucket del monolito. La
  configuración actual no está probada en stage ni aprobada como reemplazo.
- `rateLimitBucketCleanup` se retira al apagar ECS y no se migra a Go. Hasta ese
  corte el job del monolito sigue siendo su dueño. API Gateway HTTP API puede
  aplicar throttling por stage o ruta con rate y burst; es best-effort y
  compartido por ruta, por lo que usuarios distintos compiten por la cuota.
  No conserva los 100 tokens por usuario que Bucket4j asigna durante 3 minutos,
  ni su fallback por IP. API Gateway puede devolver 429, pero no restablece el
  aislamiento de cuota por usuario. La política actual de ruta no se considera
  verificada hasta medirla en stage. No crear schedule Go para este job.

### Medición de stage

El bloque K añade pruebas k6 de solo lectura en `docs/loadtest.md`. El escenario
`read-load` consulta el GET público de planes y observa errores, latencia y
429; empieza como baseline sin fallar por umbrales y aplica
`tools/loadtest/thresholds.json` solo en modo `enforce`. Esto permite observar
el throttle de esa ruta en stage, pero no mide cuota por usuario, no reproduce
el bucket local por Cognito del monolito y no cambia los valores de Terraform.
La comparación de Cloudflare por IP/ruta, API Gateway por ruta y PostgreSQL por
usuario sigue pendiente de decisión del dueño. Plan de Cloudflare, resultado
de stage y cualquier costo real permanecen **NO VERIFICADO**.

### Opciones de reemplazo por evaluar

| Opción | Alcance | Costo | Riesgo | Esfuerzo |
| --- | --- | --- | --- | --- |
| Cloudflare por IP y ruta | Frena una IP para una ruta antes de llegar a AWS; no representa al usuario autenticado del bucket de Bucket4j. | **NO VERIFICADO**: depende del plan, add-ons, cantidad de reglas y zona del dueño. Cloudflare publica disponibilidad distinta por plan; falta revisar la cuenta real. | Usuarios detrás de NAT pueden compartir límite; la IP puede cambiar y la clave no mantiene los 100 tokens por usuario. | Bajo/medio si el plan ya permite las reglas; validar expresiones, ventana, acción, 429 y bypasses en stage. |
| API Gateway por ruta | Aplica objetivos rate/burst a cada route key; configuración actual está en Terraform. | Costos ordinarios de solicitudes y transferencia; impacto marginal específico de throttling requiere confirmar la factura/configuración de la cuenta. | Best-effort y compartido entre usuarios de la ruta; no conserva cuota por usuario ni el fallback IP del monolito. | Bajo: infraestructura ya presente; falta prueba de stage y decisión del dueño. |
| Contador por usuario en PostgreSQL | Bucket/token state atomizado por Cognito user ID; IP como fallback sin identidad. | Incrementa lecturas/escrituras y consumo/conexiones de la DB compartida; requiere medir capacidad y costo. | Carga por request, fila caliente por usuario, y disponibilidad del API acoplada a PostgreSQL. No existe una tabla de rate-limit del monolito: haría falta una tabla nueva, sin alterar las tablas financieras. | Alto: definir semántica de ventana/refill, SQL atómico, expiración, fallback IP, migración, observabilidad y pruebas de concurrencia/carga. |

La documentación actual de Cloudflare describe rate limiting rules y disponibilidad
dependiente del plan ([matriz de funciones WAF](https://developers.cloudflare.com/waf/),
[rate limiting rules](https://developers.cloudflare.com/waf/rate-limiting-rules/));
esto no confirma qué plan ni cuántas reglas tiene esta zona. AWS documenta el
throttling de HTTP API como best-effort y admite configuración por ruta
([AWS HTTP API throttling](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-throttling.html)).
El dueño debe elegir una opción antes de cambiar la configuración o apagar el
job del monolito. La inspección del plan de Cloudflare queda **NO VERIFICADO**.

Fuentes adicionales: [pricing de API Gateway](https://aws.amazon.com/api-gateway/pricing/)
y [comparación HTTP API/REST API](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-vs-rest.html).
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
  por región deben medirse/confirmarse antes de activar tráfico. HTTP API no
  ofrece el throttling por cliente que REST API vincula a API keys; no tratar
  el límite por ruta como cuota individual.
