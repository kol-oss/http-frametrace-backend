---
name: queue-lifecycle
description: Implement or review Redis queue and run-lifecycle behavior. Use for submit/cancel/claim/timeout/cleanup/concurrency work.
---

# Queue / Run Lifecycle Workflow

1. Read spec baseline: FR-SIM-003/004, ADR-0004/0007, cross-cutting, and relevant mappings/contracts.
2. Model states explicitly (`queued/running/succeeded/failed/canceled` as defined by spec). Confirm allowed transitions; cancel only when spec allows (queued).
3. Enforce invariants atomically:
   - one active run per user;
   - global bounded concurrency (`MAX_CONCURRENT_RUNS` default/limits per spec);
   - FIFO claim;
   - idempotent submit via `idempotency_key` where required.
4. Implement Redis operations with timeouts and atomic Lua/transactions where needed; keep Postgres as canonical run record.
5. Handle recovery: startup orphan reconciliation; timeout/failure/cancel cleanup of containers/resources.
6. Tests: transition matrix, concurrent claim race, duplicate submit, cancel queued/not-running, orphan cleanup.
7. Report: state machine impact, keys/scripts used, spec IDs, verification.
