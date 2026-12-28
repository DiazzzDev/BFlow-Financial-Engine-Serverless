# Excepciones de seguridad Terraform

Estas excepciones conservan la configuración actual. Semgrep las suprime de
forma puntual porque requieren una decisión de plataforma antes de cambiar
recursos desplegados.

## Umbral de Semgrep

El workflow ejecuta `semgrep scan --config auto --severity ERROR --error`.
Solo la severidad `ERROR` bloquea CI; `WARNING` e `INFO` quedan como avisos.
Las supresiones son por regla y recurso, con referencia a esta documentación;
no se desactivan reglas globales.

## CloudWatch Logs sin clave KMS propia

- **Recursos:** grupos de logs de authz, APIs públicas y de lectura/escritura,
  webhooks, mantenimiento, recibos, recurrencia y API Gateway.
- **Riesgo:** CloudWatch Logs cifra todos los grupos en reposo con cifrado
  administrado por el servicio. El proyecto no controla una clave KMS propia
  para definir acceso, rotación y auditoría por clave. [AWS documenta el cifrado
  administrado por CloudWatch Logs](https://docs.aws.amazon.com/AmazonCloudWatch/latest/logs/data-protection.html).
- **Razón:** no se ha aprobado ni configurado una clave KMS del proyecto con
  política, responsables y ciclo de vida para estos grupos.
- **Revisión recomendada:** antes de producción, decidir si usar una clave
  compartida o claves separadas por entorno, fijar sus responsables y permisos,
  y habilitarla junto con una revisión del acceso y retención de logs.
- **Regla suprimida:** `terraform.aws.security.aws-cloudwatch-log-group-unencrypted`.

## Lambda sin X-Ray

- **Recursos:** funciones authz, APIs públicas y de lectura/escritura,
  webhooks, mantenimiento, recibos y recurrencia.
- **Riesgo:** no hay trazas distribuidas de las invocaciones; investigar
  latencia y fallos que crucen servicios puede requerir correlacionar logs a
  mano.
- **Razón:** la instrumentación agrega volumen de telemetría y costo. Aún no
  hay una decisión del dueño de observabilidad sobre muestreo, retención y
  presupuesto de X-Ray.
- **Revisión recomendada:** decisión pendiente de observabilidad. Acordar
  muestreo, retención, costo y responsables; después habilitar X-Ray si la
  operación lo requiere.
- **Regla suprimida:** `terraform.aws.security.aws-lambda-x-ray-tracing-not-active`.

## Variables de entorno Lambda sin clave KMS propia

- **Recursos:** funciones authz, APIs públicas y de lectura/escritura,
  webhooks, mantenimiento, recibos y recurrencia.
- **Riesgo:** Lambda cifra las variables en reposo con una clave KMS
  administrada por AWS; no hay una clave propia con política de acceso y
  auditoría controladas por el proyecto. [AWS documenta este cifrado
  predeterminado](https://docs.aws.amazon.com/lambda/latest/dg/configuration-envvars-encryption.html).
  Las credenciales de servicio se resuelven desde SSM en ejecución y las
  variables contienen configuración y nombres de parámetros.
- **Razón:** no se ha aprobado una clave del proyecto ni su política; la
  aplicación mantiene los valores sensibles en SSM y KMS de SSM.
- **Revisión recomendada:** al revisar las claves de producción, confirmar qué
  valores van en entorno y si necesitan una CMK dedicada; documentar permisos,
  rotación y separación por entorno antes de activar `kms_key_arn`.
- **Regla suprimida:** `terraform.aws.security.aws-lambda-environment-unencrypted`.
