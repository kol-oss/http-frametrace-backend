---
paths:
  - "**/*redis*"
  - "**/*queue*"
  - "**/*worker*"
  - "**/*job*"
---

# Redis / Queue Rules

- Redis is for coordination/queueing state as defined by specs (run queue, bounded concurrency), not canonical durable business data. Postgres remains source of truth for run records.
- Make queue operations atomic and idempotent. Use Redis transactions/Lua/scripts where multi-step atomicity is required (enqueue+position, claim, cancel mark, dedupe).
- Use a clear key schema with namespaces and TTLs where appropriate, e.g. `hft:runs:queue`, `hft:runs:active`, `hft:run:{id}:lock`; document keys in code near usage.
- Enforce bounded concurrency and FIFO claim rules per specs/ADRs (one active run per user, global max concurrent runs, atomic claim, startup orphan reconciliation).
- Handle retries safely: workers must tolerate duplicate delivery/restarts; use idempotency keys/run IDs to avoid double execution.
- Never block forever: all Redis calls take context with timeout. Handle reconnects/errors; fail run transitions explicitly.
- Cancellation/cleanup: cancel is allowed only in states permitted by spec (queued). On worker startup/recovery, reconcile orphaned "running" jobs against real container/process state and mark failed/cleaned as specified.
- Do not store secrets or raw sensitive payloads in Redis values/streams. Keep payloads minimal (IDs/state/timestamps).
