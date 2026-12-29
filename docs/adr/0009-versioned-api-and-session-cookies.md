# ADR-0009: Versiones de API y cookies de sesión

- Estado: aceptado para Q18.
- Fecha: 2026-12-24.

## Decisión

Las rutas v1 y v2 de una operación implementada llegan a la misma integración
Lambda. `platform/apigw` convierte `/api/v2/` a la clave interna v1, conserva
el path original en `Request.Path` y resuelve `POST /api/v2/transfers` a la
clave histórica `POST /api/v1/tranfers`. El mapa completo de operaciones y
flags está en `docs/v2-endpoint-map.json`. Terraform registra los dos
prefijos para las rutas que ya tienen handler.

Las cookies de `/auth/session` usan como `Path` el prefijo de versión recibido:
`/api/v1` o `/api/v2`. `Request.SessionCookiePath` implementa este contrato
para el handler de sesión. El código Java actual configura un path fijo con
`app.auth.session-cookie-path` (por defecto `/api/v1/auth/session`) en
`../BFlow-Backend/src/main/java/bflow/auth/services/CognitoSessionService.java:35`
y lo aplica en `:189-193`; el path por solicitud es una decisión autorizada
para permitir sesiones v1 y v2 durante el corte. `internal/session` implementa
este contrato en Go; sus tests cubren emisión y restauración por prefijo. La
operación de contraseña federada usa la autorización Cognito del request.

El authorizer acepta los App Clients web, mobile y bflow-mcp. Terraform obtiene
sus audiences de `TF_VAR_cognito_web_client_id`,
`TF_VAR_cognito_mobile_client_id` y `TF_VAR_cognito_mcp_client_id`; no se
guardan aquí valores de configuración.

## Consecuencias

- Los clientes existentes pueden seguir usando rutas v1 mientras cada flag
  del frontend activa su ruta v2 correspondiente.
- Transferencias v2 usan `/api/v2/transfers`; el alias v1 conserva
  `/api/v1/tranfers`. No se crea `/api/v1/transfers`.
- La configuración real de los tres App Clients, el authorizer de AWS y la
  emisión de cookies en stage quedan **NO VERIFICADO**.
