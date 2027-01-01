# Serverless documentation

These are the current migration sources:

- [Production readiness](production-readiness.md): release blockers and evidence still needed in AWS/stage.
- [Endpoint map](v2-endpoint-map.json): route implementation and parity status. The checker also reads [parity exceptions](parity-exceptions.md).
- [Job ownership](job-ownership.md): current implementation, lock, and schedule for each job.
- [Deployment pipeline](deployment-pipeline.md) and [database migrations](database-migrations.md): workflow and schema ownership.
- [Cutover plan](cutover-plan.md): traffic, scheduler handoff, ECS shutdown, and rollback.
- [Isolated parity harness](../tools/monolith-isolated/README.md): how to run local comparisons.
- [ADRs](adr/): durable design decisions.

The architecture site is in [architecture](architecture/README.md).
