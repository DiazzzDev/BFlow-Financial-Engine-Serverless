# Contributing to BFlow Serverless

Thank you for contributing.

## Guidelines

- Keep pull requests focused and explain the behavior change.
- Follow the existing Go and application workflow conventions.
- Include tests for changed behavior and update relevant documentation.
- Never commit credentials, generated Lambda ZIPs, or production data.

## Checks

Run the Go unit and isolated PostgreSQL integration suite with Docker Compose:

```powershell
docker compose up -d postgres
docker compose run --rm test
docker compose down
```

GitHub Actions in this repository runs Go tests and quality checks, Lambda
package validation, migration-grant checks, Semgrep, Trivy, and Gitleaks.
Terraform formatting, validation, security scans, and deployment are owned by
[BFlow-Infrastructure](https://github.com/DiazzzDev/BFlow-Infrastructure).
Changes to API behavior should include isolated parity coverage where the
harness supports that route.

## Pull requests

Describe the change, why it is needed, and the checks you ran. Call out infrastructure or database changes and any production rollout requirements. Do not include secrets in the pull request description or test fixtures.

By contributing, you agree that your contributions are licensed under the MIT License and may be used, modified, distributed, and commercialized as part of BFlow.
