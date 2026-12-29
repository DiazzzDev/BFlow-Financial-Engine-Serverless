# Isolated monolith parity harness

This Compose file is intentionally separate from `BFlow-Backend/docker-compose.yml`.
It does not read `.env.local`, does not publish Postgres, has no persistent
database volume, and places runtime services on an internal-only Docker
network. The monolith source is mounted read-only and copied into a temporary
build container without `.env*`, `.git`, or `target`; Maven dependencies are
downloaded by that build-only container. The resulting app runs from a separate
container on the isolated network, against disposable Postgres, and applies the
monolith's own Flyway migrations. A fixed Node proxy is the only service with a
host-published port; it forwards requests only to the monolith. No monolith
source files are changed.

The app itself has no published port and cannot access the internet. Only the
fixed proxy is published at `127.0.0.1:18080`. A local JWKS server uses the
test-only public key under `jwks/`; Go parity tests sign tokens with the
matching ignored private key. AWS/Wompi values are dummy values, AWS metadata
lookup is disabled, and SQS queue URLs point at an unused loopback port.

The `joblock` profile verifies both directions of the Go/ShedLock contract on
the disposable monolith database. Its Java probe calls the monolith's actual
`SchedulingErrorConfiguration.lockProvider` bean method and
`DefaultLockingTaskExecutor`. Go checks that a lock held by that provider
blocks Go, and that a Go lock causes the ShedLock executor to skip its task.
The probe is reachable only on the isolated Docker network.

## Start and export the contract

Run these commands from the `bflow-serverless` repository root in PowerShell:

```powershell
docker run --rm -v "${PWD}:/work" -w /work node:22-bookworm node tools/monolith-isolated/generate-test-jwks.js
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated up -d edge
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated ps
New-Item -ItemType Directory -Force tools/monolith-isolated/out
Invoke-WebRequest -UseBasicParsing http://127.0.0.1:18080/v3/api-docs/frontend-api -OutFile tools/monolith-isolated/out/frontend-api.json
```

Compose reports the monolith healthy only after Spring starts, Flyway finishes,
and the grouped OpenAPI endpoint responds. Running `parity-test` automatically
applies the idempotent synthetic fixture SQL after Flyway and before tests. The
test shares the same private Docker network and database:

```powershell
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated --profile parity run --rm parity-test
```

Run the separate lock interoperability check with:

```powershell
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-joblock --profile joblock run --rm joblock-parity
```

Stop and remove the disposable DB and network when done. The named Maven and Go
module caches are not database data:

```powershell
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-isolated down
docker compose -f tools/monolith-isolated/compose.yml -p bflow-scope2-joblock down
```

Do not run the monolith's regular Compose file for this workflow. It loads
`.env.local`, publishes its database on host port 5432, uses fixed container
names, and persists Postgres data.

The JWKS signing key is generated locally for each test run under the ignored
`tools/monolith-isolated/generated/` directory. Never commit or share the
private key.
