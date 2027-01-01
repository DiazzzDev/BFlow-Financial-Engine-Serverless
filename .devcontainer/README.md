# Devcontainer

The image uses the Go 1.27 minor release required by `go.mod`; the repository
toolchain is Go 1.27.5. The `1-1.27-bookworm` tag does not exist;
`mcr.microsoft.com/devcontainers/go:1.27-bookworm` was verified with
`docker manifest inspect` and is the closest available tag.

`golangci-lint` is pinned to 2.16.0, as in `go-quality.yml`. Terraform 1.17.3
is included for infrastructure work. Terraform configuration now lives in
[BFlow-Infrastructure](https://github.com/DiazzzDev/BFlow-Infrastructure);
that repository is the source of truth for its Terraform version and workflow.

## AWS development

The container does not mount `~/.aws` or import credentials from the host.
Configure IAM Identity Center inside the container and choose a sandbox profile
with minimal permissions, preferably read-only:

~~~sh
aws configure sso --profile bflow-dev-readonly
aws sso login --profile bflow-dev-readonly
export AWS_PROFILE=bflow-dev-readonly
aws sts get-caller-identity
~~~

Do not save tokens, keys, or credential files in the repository. Production
access requires explicit approval from the owner and the approved production
role.
