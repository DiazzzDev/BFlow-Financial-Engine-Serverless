# Estado para operar BFlow sin depender del monolito

## Criterio

“Independiente” significa que el tráfico, los procesos programados, la identidad,
los efectos externos, la base de datos y el despliegue pueden funcionar sin una
tarea ECS activa. Tener un paquete Go o recursos Terraform no demuestra por sí
solo que el flujo esté completo: los servicios AWS/Supabase en producción y el
cutover aún no se han verificado.

La matriz describe el checkout serverless actual. `docs/v2-endpoint-map.json`
se reconcilió durante Q18 y se actualizó después para Authentication:
registra 101 operaciones lógicas (69 implementadas y 32 pendientes). Las tablas
HTTP de `docs/alcance4-inventario.md` conservan el snapshot histórico Q19; para
estado HTTP usa el mapa v2 y para jobs usa las tablas actualizadas de ese
inventario. Estos conteos describen cobertura en código, no despliegue ni
verificación de integraciones en producción.

## Módulos pendientes para independencia

| Módulo | Cobertura que ya existe en serverless | Qué falta antes de quitar ECS | Prioridad / estado |
| --- | --- | --- | --- |
| API financiera: dashboard, wallets, categorías, budgets, ingresos, gastos, transferencias e historial | Lambdas de lectura/escritura, API Gateway y repositorios PostgreSQL. | Reconciliar todas las rutas y contratos v1/v2 con OpenAPI vigente; validar aislamiento/permisos en AWS, pruebas con canario y resultados financieros en stage. | Bloqueante de cutover: verificación real y mapa de rutas. |
| Auth, sesión y perfil | Cognito authorizer; establish/restore/logout con cookies HttpOnly; sync/bootstrap, password federada y GET/PATCH de perfil. | Completar picture/export y probar sesiones y password contra Cognito en stage. El borrado/cancelación de cuenta se mantiene en Q26. | Parcial; Authentication está implementada en código. |
| Invitaciones de wallet y notificaciones | Lógica de invitaciones, notificaciones, plantillas y adapters SES/FCM en el código. | Verificar SES/FCM con cuentas de stage, configuración/secretos de runtime, retry y transición de estados; demostrar que no dependen del monolito. | Implementado en código; entrega real no verificada. |
| Recibos y OCR | API de recibos, upload S3, Lambdas de request/result, SQS, SNS y Textract en Terraform. | Validar IAM, bucket/colas/tópicos, callbacks, reintentos/DLQ, deduplicación y ciclo completo en AWS con datos sintéticos. | Código e infraestructura presentes; stage no verificado. |
| Files | Lambda y endpoints de presigned upload/complete/download. | Verificar autorización por usuario, CORS/S3, permisos mínimos y limpieza de objetos huérfanos; migrar el cleanup scheduler. | Parcial: endpoint existe, lifecycle/operación completa no demostrada. |
| Suscripciones y pagos | Webhook Polar, cinco operaciones HTTP, vencimiento, recordatorio por fan-out y reconciliación; paridad Docker local con estado de DB. | Verificar Polar, SQS, SES y FCM reales en stage; mantener EventBridge deshabilitado hasta el corte. Wompi está retirado del objetivo vigente. | Código y paridad local; servicios reales y cutover no verificados. |
| Recurrencias | Dominio/worker Go y EventBridge schedule definida en Terraform, inicialmente deshabilitada. | Completar/confirmar endpoints CRUD e integración API Gateway; probar ejecución, idempotencia, conciliación y reversa; habilitar solo durante cutover controlado. | Worker presente; API/operación de stage incompleta. |
| Gmail imports | No hay módulo Gmail/OAuth/sync completo en el repo. | OAuth y custodia/cifrado de tokens, status/connect/callback/sync/imports, worker asíncrono, SQS/Textract y cleanup. | Pendiente. |
| Importación CSV | No hay módulo de importación CSV completo. | Parser/validación, reglas de merchant/category, importación transaccional, idempotencia y contrato de errores. | Pendiente. |
| Jobs de mantenimiento | Limpieza de idempotencia, worker recurrente, OCR, invitaciones, archivos y tres jobs de suscripciones; schedules de Terraform declaradas y apagadas por diseño. | Migrar borrado de cuenta y Gmail; aceptar o rechazar el retiro de `rateLimitBucketCleanup`; verificar integraciones y ownership en stage. | Código y paridad local; servicios reales y cutover no verificados. |
| Migraciones y ownership PostgreSQL | `db/migrations/` y workflow Flyway independiente; CI revisa grants. | Completar handoff: detener Flyway al arrancar ECS, confirmar historial sin rebaseline, usuario migrador separado, rol runtime sin DDL y permisos de nuevas tablas. Mantener expand/contract durante convivencia. | Bloqueante hasta handoff confirmado. |
| Infraestructura y control de releases | CI de calidad interna, scans, Terraform validate, empaquetado de Lambdas y flujo manual plan/apply con ambientes. | Bootstrap/import del estado remoto por ambiente, roles OIDC reales, GitHub approvals, variables, alarmas/budgets y plan revisado por la cuenta AWS. | Pipeline preparada; configuración real pendiente. |
| Cutover y operación | Runbooks de deploy, rollback y arquitectura. | Confirmar rutas/orígenes Cloudflare, observabilidad, métricas/SLO, alarmas, ensayo de reversa y prueba pública de cada ruta. Solo entonces apagar ECS. | Bloqueante; no ejecutar todavía. |

## Lectura de la tabla

- “Implementado en código” no equivale a “listo en producción”. Las integraciones
  con Cognito, Supabase, S3, SES, FCM, SQS/SNS, Textract y Polar siguen sin
  evidencia de ejecución contra la cuenta objetivo.
- El monolito continúa siendo dueño de Flyway según el handoff. No deshabilitar
  ECS hasta transferir ese ownership y comprobar el estado/import de Terraform.
- La eliminación de cuentas se excluye deliberadamente del cierre de estos
  flujos críticos; debe recibir su ciclo E2E independiente antes de considerarse
  cubierta en la migración total del producto.
- Las pruebas de paridad siguen siendo una herramienta local de comparación,
  fuera de la CI de calidad interna. CI no necesita checkout del monolito.

## Secuencia recomendada

1. Actualizar el mapa de rutas contra el OpenAPI vigente y cerrar frontend auth,
   profile picture/export, files y API de recurring.
2. Completar el ciclo de suscripción y los jobs que lo sostienen; migrar Gmail y
   CSV imports según el inventario real del monolito.
3. Probar recibos/OCR, Cognito, DB, notificaciones y webhooks en stage; cerrar
   permisos, retries, DLQ, alarmas y procedimientos de recuperación.
4. Transferir ownership de migraciones y bootstrap/importar estado Terraform
   por ambiente; revisar planes sin crear recursos duplicados.
5. Hacer canary y reversa de rutas con datos sintéticos; detener ECS solo cuando
   cada endpoint/job retenido tenga destino y evidencia de operación.

Referencias: [pipeline y runbook](deployment-pipeline.md),
[plan de cutover](cutover-plan.md),
[inventario histórico de endpoints/jobs](alcance4-inventario.md),
[mapa v2 pendiente de reconciliar](v2-endpoint-map.json).
