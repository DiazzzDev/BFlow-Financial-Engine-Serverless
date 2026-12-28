# Alcance: Legal y Contacto

Este slice migra los dos controladores del monolito a Go y los registra en el
HTTP API existente. No añade tablas ni cambia Flyway.

## Legal

- Ruta: `GET /api/v1/legal/{documentType}`; pública, igual que el monolito.
- Tipos: `privacy`, `terms`, `cookies`.
- Idioma: query `lang`, default `en`; admite `en` y `es`.
- Respuesta: envelope estándar con `documentType`, `language`, `lastUpdated`,
  `content` y `contactEmail`; fecha `2026-05-01`, correo
  `support@bflow-studio.com`.
- Los seis Markdown originales se empaquetan dentro de la Lambda bajo
  `internal/legal/documents/`.

## Contacto

- Ruta: `POST /api/v1/contact`; protegida con Cognito JWT como en Spring
  Security, donde solo Legal está en `permitAll`.
- JSON: `name` (máx. 100), `email` (máx. 254, formato email), `subject` (máx.
  150) y `message` (máx. 5000); todos obligatorios.
- Éxito: `202 Accepted`, cuerpo vacío.
- Destino y asunto: `SUPPORT_EMAIL` y `[BFlow Contact] <subject>`.
- El remitente se resuelve desde el parámetro SecureString de SES. Terraform
  otorga permiso `ses:SendEmail` limitado a la identidad remitente y el rol
  puede leer solo ese parámetro. Nombre, email, asunto y mensaje se escapan al
  renderizar HTML.

## Infraestructura

Terraform registra Legal con autorización `NONE` y Contacto con JWT. Cada
función tiene log group propio. Configura los ZIP `legal.zip` y `contact.zip`
con el ciclo de build documentado en el README. Contacto usa las variables
Terraform existentes `ses_from_email_parameter_name`, `ses_from_identity_arn`,
`support_email` y `email_logo_url`.

El código y la ruta quedan preparados localmente. Antes de contar este slice
como paridad cerrada, compara ambos endpoints con el monolito en el harness,
valida el remitente SES y la ruta legal pública en stage, y verifica que el
sitio web consuma la misma forma de respuesta. No hay evidencia de esas
verificaciones remotas en este checkout.
