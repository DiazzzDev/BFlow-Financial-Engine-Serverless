# Pipeline de infraestructura y Lambdas

## Qué ejecuta cada workflow

| Workflow | Cuándo | Qué controla |
| --- | --- | --- |
| `ci.yml` | Pull request y push a `main`/`develop` | Orquesta calidad interna Go, calidad Terraform/artifacts y análisis de seguridad. |
| `go-quality.yml` | Reusable desde CI | `gofmt`, tests unitarios, `go vet`, tamaño de archivos, golangci-lint, govulncheck y pruebas PostgreSQL con `REQUIRE_INTEGRATION=1`. |
| `infra-ci.yml` | Reusable desde CI | `terraform fmt -check`, `init -backend=false`, `validate`, checker de grants y build/validación de todos los paquetes Lambda. No asume roles AWS. |
| `security.yml` | Reusable desde CI | Gitleaks, Semgrep y Trivy para dependencias, secretos y Terraform. |
| `codeql.yml` | PR/push a ramas principales, semanal y manual | Análisis CodeQL de Go. |
| `database-migrations.yml` | Validación de migraciones; ejecución manual para ambientes | Verifica grants y aplica Flyway como paso separado del deploy de infraestructura. |
| `deploy.yml` | Manual desde `main` | Construye artefactos, crea un plan Terraform guardado y, tras aprobación del environment, aplica exactamente ese plan. |
| `architecture-pages.yml` | Push de cambios en `docs/architecture` y manual | Publica el diagrama web de arquitectura. |

`deploy.yml` valida en plan que estén presentes los inputs Terraform obligatorios
y que no queden placeholders; después de asumir el rol de plan comprueba el
account ID esperado y la existencia/tipo de los parámetros SSM y el secreto de
Gmail por metadata, sin leer sus valores. `apply` repite el control de estado,
backend, rol y account ID en su propio environment. Revisa
[`pipeline-iam.md`](pipeline-iam.md) antes de configurar los cuatro environments.

El CI de PR no recibe credenciales AWS ni aplica infraestructura. CI valida el código y la infraestructura contenida en este repo; no clona el monolito ni ejecuta pruebas de paridad. La comparación de comportamiento con el monolito queda como herramienta local de migración, fuera del gate de calidad interna.

## Preparación inicial de estado remoto

El backend usa S3 y locking nativo de Terraform (`use_lockfile`). Terraform debe ser 1.10 o superior. El bucket de estado debe existir antes de `terraform init` y tener versionado, cifrado, acceso público bloqueado y política IAM limitada al prefijo `bflow-serverless/`. Mantén los entornos en claves independientes:

```text
bflow-serverless/staging.tfstate
bflow-serverless/production.tfstate
```

El primer estado se prepara fuera de `deploy.yml`, en una ventana controlada:

1. Crear el bucket seguro de estado y habilitar versionado y cifrado.
2. Preparar el rol de lectura/plan y el rol de apply con OIDC limitado al repositorio y a la rama `main`. El rol de apply también puede operar el objeto de estado y su lockfile.
3. Ejecutar `terraform init -backend=false` y revisar `terraform plan` con variables del entorno.
4. Para recursos existentes, importar cada recurso al estado correspondiente antes de cualquier apply. No marques `TF_STATE_READY=true` hasta revisar que el plan no pretende recrear recursos productivos.
5. Guardar una copia protegida del estado inicial y validar `terraform plan` sin cambios inesperados.

El workflow de despliegue se niega a continuar mientras `TF_STATE_READY` no sea `true`; es una barrera explícita para impedir que un estado vacío cree duplicados. El workflow no crea el bucket de estado.

## GitHub Environments

Crear cuatro ambientes: `staging-plan`, `staging`, `production-plan` y `production`.

- En los cuatro environments, definir `TF_STATE_READY=true`, `TF_STATE_BUCKET`, `AWS_REGION` y el `AWS_ACCOUNT_ID` esperado de 12 dígitos.
- En `staging-plan` y `production-plan`, definir `AWS_PLAN_ROLE_ARN` y el secret `TF_VARS_HCL` con valores del entorno. El preflight comprueba variables requeridas y placeholders sin imprimir valores.
- En `staging` y `production`, definir `AWS_APPLY_ROLE_ARN`. El preflight de apply vuelve a validar variables de backend y cuenta para ese environment.
- Configurar `production` con required reviewers y restricción de rama `main`. Se recomienda requerir aprobación también para `production-plan` cuando la lectura de estado/plan sea restringida.
- En la confianza OIDC, restringir `sub` al repositorio y environment que corresponda. El rol plan debe permitir leer estado, locks y datos AWS requeridos por Terraform, pero no mutar recursos. El rol apply recibe permisos de mutación acotados a los recursos del stack y al prefijo de estado.

`TF_VARS_HCL` debe establecer todas las variables requeridas por Terraform, incluyendo región, Cognito, nombres de parámetros SSM, bucket privado de recibos, SES, URLs de correo, direcciones de soporte y `alert_email`. No poner valores secretos de base de datos o Polar ahí: Terraform recibe los nombres de parámetros SSM, no su contenido. Después del apply, SNS envía un correo de confirmación a `alert_email`; abrirlo y confirmar la suscripción para empezar a recibir alarmas.

En las reglas de protección de `main`, exigir el check `CI / Required checks`. Ese job agregado falla si no pasan Go/unit e integration, infraestructura/artifacts y seguridad (Gitleaks, Semgrep y Trivy). El workflow de deploy invoca ese mismo CI para el commit de `main` y no empieza a crear paquetes ni el plan hasta que todos sus jobs terminen en verde. También descarga `lambda-packages` y el plan guardado antes de aplicar, para que Terraform pueda abrir los ZIPs referenciados por el plan.

## Promoción y operación

1. Integrar cambios en `main` después de que CI y CodeQL pasen.
2. Ejecutar `Deploy infrastructure` en `main`; indicar `staging` o `production` y el identificador del cambio.
3. Revisar el summary del plan. El plan se guarda como artifact de un día y el apply usa ese mismo archivo.
4. Para producción, aprobar el job del environment `production`. Rechazarlo si cambió el estado, el diff no corresponde al cambio o el plan propone reemplazos no revisados.
5. Verificar health checks, logs y endpoints del ambiente. Para promoción a producción, repetir el workflow con `production`; genera un plan propio contra su estado.

La migración de base de datos sigue siendo un workflow independiente y debe ejecutarse antes de desplegar Lambdas que dependan de una expansión de esquema. Mantener compatibilidad hacia atrás para poder volver al artefacto anterior. Un rollback de infraestructura/código se realiza con un nuevo plan desde el commit/release deseado; no restaurar a ciegas una versión antigua del estado.

## Límites actuales

- La pipeline no crea el bucket de estado, roles OIDC, environments ni reglas de aprobación; se configuran una sola vez en AWS/GitHub.
- Los roles plan/apply y sus permisos reales AWS están **NO VERIFICADO** hasta que un plan staging y un apply staging pasen con esos roles. La especificación de acciones mínimas está en [`pipeline-iam.md`](pipeline-iam.md); no considerar prod listo por un CI verde.
- El deploy está deliberadamente restringido a `main` y solo construye artefactos Go para `linux/arm64`.
- No se ejecuta Terraform apply en PR, push, ni durante el arranque de una Lambda.
- El summary expone el diff de Terraform; por eso no se deben pasar secretos en `TF_VARS_HCL`. Los secretos de runtime siguen en SSM/Secrets Manager.
