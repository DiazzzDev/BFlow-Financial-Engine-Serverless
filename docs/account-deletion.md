# Q26: ciclo de vida y borrado de cuentas

## Operaciones y periodo de espera

La API de `users` tiene cinco operaciones nuevas en este slice: GET/PATCH de
foto de perfil, exportación, solicitud `DELETE /users/me` y cancelación. La
solicitud cambia `ACTIVE` a `PENDING_DELETION` y guarda la hora; la cancelación
solo funciona dentro de ese estado, lo revierte a `ACTIVE` y borra la hora.
La cuenta queda elegible 30 días después de la solicitud. El correo de
solicitud/cancelación es best-effort. La exportación entrega JSON con perfil,
wallets a los que pertenece y sus gastos/ingresos; el formato es
`bflow-user-data-export-v1`. La foto permite JPEG/PNG hasta 2 MiB y pasa por
validación de tipo, firma y moderación antes de guardarse en S3.

Las rutas nuevas tienen aliases v1/v2 en `terraform/main.tf`. Las fotos de
perfil son públicas para lectura; la descarga comprueba que el usuario tenga
`picture_source=S3`. El borrado usa la Lambda `bflow-maintenance`, el lock
ShedLock `accountHardDeletion` y la schedule `bflow-account-hard-deletion`,
declarada `DISABLED`.

## Comportamiento heredado y orden

La lectura del monolito (`BFlow-Backend/src/main/java/bflow/auth/scheduler/AccountHardDeletionTask.java`;
`auth/services/ServiceAccountHardDelete.java`) muestra una ejecución diaria a
las 03:00, un mínimo de 30 días y manejo por usuario: un fallo se registra y no
impide intentar los siguientes. Go conserva el orden de esas operaciones:

1. Bloquea la cuenta vencida y confirma que existe el usuario de sistema
   `00000000-0000-0000-0000-000000000001`.
2. Borra budgets y recurrencias del usuario; clasifica cada wallet por número
   de miembros.
3. Para cada wallet personal, obtiene las keys de recibos antes de borrar
   transfers, expenses, incomes, receipt uploads y filas de stored files; luego
   elimina esos objetos de S3.
4. Reasigna al usuario fantasma las contribuciones financieras que sobreviven
   en wallets compartidas, receipt uploads supervivientes y la propiedad de los
   archivos de recibo aún referenciados. Borra memberships y wallets personales.
5. Reasigna subscriptions y payments al usuario fantasma y conserva el email
   original en `billing_email` para facturación e historial.
6. Elimina la identidad de Cognito y después la fila `users`.

El orden externo observado en `ServiceAccountHardDelete.java:68-129,138-163`
es: primero las mutaciones SQL de la transacción, después los objetos S3 de
recibos personales, después Cognito y por último el `DELETE` de la fila `users`
(el commit de PostgreSQL llega al salir de la transacción). Go usa el mismo
orden en `account_deletion_repository.go`: cambios DB, S3 dentro de la
transacción, Cognito y borrado final del usuario. No hay divergencia de orden.

El historial financiero de wallets compartidas y los registros de facturación
se conservan. Las fotos de perfil con `picture_source=S3` se conservan, como en
el monolito. No se borra un archivo de S3 mientras una fila seleccionada siga
referenciándolo.

## Fallos parciales, simulación y verificación

PostgreSQL agrupa los cambios de filas por usuario en una transacción. S3 y
Cognito quedan fuera de esa transacción: si se borran objetos y después falla
S3 o Cognito, PostgreSQL hace rollback, pero no puede restaurar objetos ya
borrados. Si Cognito acepta el borrado y falla después el commit de PostgreSQL,
puede quedar la fila pendiente sin identidad. El job registra el error,
continúa con otras cuentas y reintenta elegibles en el siguiente tick; no hay
rollback distribuido. El resultado de esos fallos con los servicios reales y
la semántica de reintento para una identidad Cognito ausente siguen
**NO VERIFICADO**.

Un evento de mantenimiento sin `dryRun` (o con `dryRun:true`) solo consulta
PostgreSQL. Emite por cuenta las wallet IDs compartidas/personales, keys de
recibos, conteos por tipo, presencia de identidad Cognito y si la foto se
conservaría. No llama a S3 ni Cognito. Un evento explícito `dryRun:false` solo
puede borrar si `ACCOUNT_HARD_DELETION_ENABLED=true`; la variable tiene default
`false` y en ese estado convierte la ejecución en dry-run aunque EventBridge
mande `dryRun:false`. Terraform deja la schedule `DISABLED` y omite las cinco
rutas Q26 (alias v1 y v2) por defecto. Para habilitarlas se requieren ambas
variables, de forma separada, con aprobación del dueño.

La prueba local requerida está en
`internal/maintenance/account_deletion_integration_test.go`: usa PostgreSQL
aislado y fakes S3/Cognito para comprobar el dry-run sin efectos, rollback ante
fallos de S3, Cognito y PostgreSQL después de las llamadas externas, reintento,
idempotencia al repetir el job, límites de los días 29/30/31, igualdad exacta
del cutoff y cambio de zona horaria alrededor del inicio de DST. El fixture
guarda su email generado y exige que quede asociado al snapshot de facturación.
Tests unitarios verifican las cinco rutas, control de propietario, archivos,
exportación y que los cuatro correos lleguen al destinatario esperado con la
plantilla EN/ES correcta. Estas pruebas no son paridad HTTP contra el monolito
ni verificación AWS. Las cinco operaciones permanecen
`pendiente` en `v2-endpoint-map.json` con `implementationStatus=implementada` y
`parityStatus=NO VERIFICADO` hasta ejecutar esa paridad.
