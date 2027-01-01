# ADR-0005: proposed concurrency and connection limits

**Status: PROPOSED — not approved; Terraform is unchanged.**

## Current state

The six read Lambdas declare reserved_concurrent_executions = -1, meaning no
per-function reserved limit. DB_POOL_MAX_CONNS uses var.db_pool_max_conns and
defaults to 1. Therefore:

```text
read connections = sum(max concurrency per function) × DB_POOL_MAX_CONNS
                 = unbounded aggregate concurrency × 1
                 = no finite maximum can be derived from Terraform
```

The effective Lambda concurrency quota, actual execution-environment count,
and pooler connection limit have not been measured: NOT VERIFIED. Concurrent
monolith and other pooler clients are also unknown. Do not assume the pooler
can support the current potential load.

## Proposed limit

As an initial value, subject to measured capacity, limit each of the six read
functions to five concurrent executions and keep DB_POOL_MAX_CONNS = 1:

```text
6 functions × 5 executions × 1 connection = at most 30 read connections
```

Pooler capacity is NOT VERIFIED. Before approval or apply, measure both sides
and keep:

```text
C_read × DB_POOL_MAX_CONNS
  ≤ pooler_max_connections - monolith_peak_connections - safety_reserve
```

Include the subscriptions Lambda if it shares the pooler; set or add its
maximum concurrency separately. Do not change Terraform in this proposal.
Apply a limit only after measurement and approval.
