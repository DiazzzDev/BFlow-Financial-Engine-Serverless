# BFlow Serverless

[![GitHub stars](https://img.shields.io/github/stars/DiazzzDev/BFlow-Financial-Engine-Serverless?style=social)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/stargazers)
[![GitHub forks](https://img.shields.io/github/forks/DiazzzDev/BFlow-Financial-Engine-Serverless?style=social)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/network/members)
[![License](https://img.shields.io/github/license/DiazzzDev/BFlow-Financial-Engine-Serverless)](LICENSE)
[![CI](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/actions/workflows/ci.yml/badge.svg)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/actions/workflows/ci.yml)
[![Contributors](https://img.shields.io/github/contributors/DiazzzDev/BFlow-Financial-Engine-Serverless)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/graphs/contributors)

Go and Terraform implementation of the BFlow backend on AWS Lambda. The project is migrating endpoints and background jobs from the Spring Boot monolith; code coverage does not by itself mean a feature is ready for production.

## Scope and readiness

The repository contains financial read/write APIs, Cognito sessions, wallet invitations, Polar webhook handling, legal/contact endpoints, and receipt OCR workers. The current endpoint inventory records **101 operations: 68 implemented and 33 pending**. The job inventory records **14 jobs: 4 implemented in Go and 10 pending**. External AWS/Supabase integrations and cutover have not yet been verified in production.

See the [low-level production readiness matrix](docs/production-readiness.md) for each pending HTTP operation, worker, and release gate. Counts are from [the v2 endpoint map](docs/v2-endpoint-map.json) and [the jobs inventory](docs/alcance4-inventario.md).

## Local checks

Docker Compose runs the Go checks and isolated PostgreSQL integration tests without installing Go locally:

```powershell
docker compose up -d postgres
docker compose run --rm test
docker compose down
```

Build Linux ARM64 Lambda ZIPs with an executable `bootstrap` at the archive root:

```powershell
docker compose run --rm test bash scripts/build-lambdas.sh
```

Terraform validation and deployment setup are in the [infrastructure runbook](docs/deployment-pipeline.md). Do not put secret values in Terraform variables or commit local configuration.

## Deployment

GitHub Actions runs Go, PostgreSQL, Terraform, artifact, and security checks. The manual deploy workflow is restricted to `main`, gates the plan on CI, and targets GitHub Environments; configure production reviewers and AWS OIDC as described in the [deployment pipeline guide](docs/deployment-pipeline.md). See also the [cutover plan](docs/cutover-plan.md).

## Contributing and license

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. This project is licensed under the [MIT License](LICENSE).
