# BFlow Serverless

[![GitHub stars](https://img.shields.io/github/stars/DiazzzDev/BFlow-Financial-Engine-Serverless?style=social)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/stargazers)
[![GitHub forks](https://img.shields.io/github/forks/DiazzzDev/BFlow-Financial-Engine-Serverless?style=social)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/network/members)
[![License](https://img.shields.io/github/license/DiazzzDev/BFlow-Financial-Engine-Serverless)](LICENSE)
[![CI](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/actions/workflows/ci.yml/badge.svg)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/actions/workflows/ci.yml)
[![Contributors](https://img.shields.io/github/contributors/DiazzzDev/BFlow-Financial-Engine-Serverless)](https://github.com/DiazzzDev/BFlow-Financial-Engine-Serverless/graphs/contributors)

Go application implementation of the BFlow backend on AWS Lambda. The project is migrating endpoints and background jobs from the Spring Boot monolith; infrastructure source and deployment are owned by BFlow-Infrastructure. Code coverage does not by itself mean a feature is ready for production.

## Scope and readiness

The repository contains financial read/write APIs, Cognito sessions, wallet invitations, Polar webhook handling, legal/contact endpoints, and receipt OCR workers. The current endpoint inventory records **101 operations: 68 implemented and 33 pending**. The job inventory records **14 jobs: 4 implemented in Go and 10 pending**. External AWS/Supabase integrations and cutover have not yet been verified in production.

See the [low-level production readiness matrix](docs/production-readiness.md) for each pending HTTP operation, worker, and release gate. Counts are from [the v2 endpoint map](docs/v2-endpoint-map.json) and [current job ownership](docs/job-ownership.md).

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

Infrastructure validation, Terraform, and plan/apply are owned by
[BFlow-Infrastructure](https://github.com/DiazzzDev/BFlow-Infrastructure). This
repo keeps application CI and Lambda package builds; see the
[central deployment guide](https://github.com/DiazzzDev/BFlow-Infrastructure/blob/main/docs/source/serverless/deployment-pipeline.md)
for infrastructure releases. Do not commit secret values or local config.

## Deployment

GitHub Actions in this repo runs Go, PostgreSQL, Lambda artifact, and
application security checks. The central `deploy-serverless.yml` workflow
validates and deploys infrastructure from BFlow-Infrastructure. See the
[cutover plan](docs/cutover-plan.md).

## Contributing and license

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. This project is licensed under the [MIT License](LICENSE).
