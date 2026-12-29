# Devcontainer

La imagen usa la versión menor Go 1.27 requerida por `go.mod`; el toolchain
preciso del repo es Go 1.27.5. El tag `1-1.27-bookworm` no existe;
`mcr.microsoft.com/devcontainers/go:1.27-bookworm` se verificó con
`docker manifest inspect` y es el tag más cercano disponible.
`golangci-lint` queda en 2.16.0, como `go-quality.yml`. Terraform queda en 1.17.3,
la versión de `infra-ci.yml`; satisface `terraform/versions.tf` (`>= 1.10.0`).

## AWS de desarrollo

El contenedor no monta `~/.aws` ni importa credenciales del host. Configura
Identity Center dentro del contenedor y elige un perfil de sandbox con permisos
mínimos, preferiblemente de solo lectura:

```sh
aws configure sso --profile bflow-dev-readonly
aws sso login --profile bflow-dev-readonly
export AWS_PROFILE=bflow-dev-readonly
aws sts get-caller-identity
```

No guardes tokens, claves ni archivos de credenciales en el repo. Producción
solo se toca con aprobación explícita del dueño y el rol de producción aprobado.
