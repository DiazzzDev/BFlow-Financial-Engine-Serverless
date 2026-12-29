# Contributing to BFlow Serverless

Thank you for contributing.

## Guidelines

- Keep pull requests focused and explain the behavior change.
- Follow the existing Go, Terraform, and workflow conventions.
- Include tests for changed behavior and update relevant documentation.
- Never commit credentials, local Terraform state, generated Lambda ZIPs, or production data.

## Checks

Run the Go unit and isolated PostgreSQL integration suite with Docker Compose:

```powershell
docker compose up -d postgres
docker compose run --rm test
docker compose down
```

Run Terraform formatting and validation without using the remote backend:

```powershell
terraform -chdir=terraform fmt -check -recursive
terraform -chdir=terraform init -backend=false
terraform -chdir=terraform validate
```

GitHub Actions also runs `go vet`, `golangci-lint`, `govulncheck`, Lambda packaging, migration-grant checks, Semgrep, Trivy, and Gitleaks. Changes to API behavior should include isolated parity coverage where the harness supports that route.

## Pull requests

Describe the change, why it is needed, and the checks you ran. Call out infrastructure or database changes and any production rollout requirements. Do not include secrets in the pull request description or test fixtures.

By contributing, you agree that your contributions are licensed under the MIT License and may be used, modified, distributed, and commercialized as part of BFlow.
