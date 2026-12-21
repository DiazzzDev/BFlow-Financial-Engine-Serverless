# ADR-0001: Layout Go y granularidad de Lambdas

- **Estado:** Aceptado
- **Fecha:** 2026-12-14

## Contexto

BFlow migra por etapas desde el monolito Spring Boot a Go en AWS Lambda, manteniendo convivencia con el monolito y la misma base PostgreSQL. El coste en reposo debe acercarse a cero y la configuración debe seguir Terraform.

## Decisión

El repositorio `bflow-serverless` será un monorepo Go con este layout:

```text
cmd/<modulo-de-dominio>/       Entradas de Lambda, una por módulo
internal/<capacidad-compartida>/Claims, respuesta, idempotencia, DB, logging
terraform/                     Recursos AWS mínimos y revisables
docs/                          Inventario, ADR y roadmap
```

Se despliega una Lambda por módulo de dominio, no por endpoint. La primera es `cmd/subscription-webhooks`: Polar y, solo si después es trivial y seguro, otros webhooks de suscripción comparten proceso, despliegue, IAM y límites operativos. La lógica específica de proveedor vive bajo `internal/<proveedor>`. No se añade una abstracción de proveedores antes de tener más de uno implementado.

Se elige una **Lambda Function URL pública** para `subscription-webhooks`: el proveedor llama un webhook servidor-a-servidor y la firma HMAC es su autenticación; por ello no aplica un authorizer Cognito. La Function URL evita el coste por petición de API Gateway y no requiere un servicio siempre activo. Solo acepta los dos paths ya publicados por `PolarWebhookController`. Toda API de usuario que se migre después usará API Gateway HTTP API con JWT authorizer de Cognito; el Go consumirá los claims ya validados y no validará ni renovará tokens.

La Function URL pública no sustituye la verificación HMAC. Terraform otorga invocación pública únicamente para la URL, limita el rol Lambda a logs y a los dos parámetros SSM configurados, y crea un log group con retención de siete días.

## Consecuencias

- `subscription-webhooks` es el límite de despliegue y concurrencia del primer dominio; no se añade gateway ni base de datos AWS.
- Function URL no proporciona authorizer ni rate limit administrado. La verificación de firma, el límite de antigüedad y la deduplicación persistente son obligatorios.
- Las funciones futuras deben conservar rutas, cuerpos, formatos de respuesta y errores del OpenAPI del monolito.
- No se crea una Lambda común para varios dominios y tampoco una Lambda por operación HTTP.
- Alcance 2 conserva seis Lambdas de dominio (`dashboard`, `wallets`,
  `transactions`, `budgets`, `categories`, `notifications`); la granularidad
  `per_domain` fue confirmada por el usuario el 2026-12-16. Las decisiones
  propuestas de edge y throttling están en [ADR-0003](0003-read-api-edge.md).

## Límites

El checkout local de `BFlow-Backend` no contiene un archivo OpenAPI en `docs/api`. La ruta de Polar se verifica en `PolarWebhookController`; el inventario de otros módulos se deriva de anotaciones Java, no es una extracción del OpenAPI contractual.

