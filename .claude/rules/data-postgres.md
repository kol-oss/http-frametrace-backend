---
paths:
  - "migrations/**"
  - "**/migrations/**"
  - "**/*postgres*"
  - "**/*pgx*"
  - "**/*sql*"
  - "**/store/**"
  - "**/repository/**"
---

# PostgreSQL Rules

- Treat DB schema as a versioned contract: changes go through migrations only (no manual prod drift). Prefer a single migration tool (e.g. goose or golang-migrate) and make migrations runnable in CI.
- Migrations must be deterministic and ordered. Write forward migrations for every schema change; include rollback/down only when the chosen tool/policy supports it safely.
- Design for constraints: use primary keys, foreign keys, `NOT NULL`, unique/index constraints, and check constraints that reflect spec invariants (e.g. one active run per user, allowed states).
- Model run state transitions explicitly; use transactions for multi-step state changes. For queue/claim operations, use atomic SQL (`UPDATE ... WHERE ... RETURNING` / `SELECT ... FOR UPDATE`) to prevent double-claim.
- Use `pgx`/`database/sql` with context timeouts. Never build SQL by string-concatenating untrusted input; use parameters.
- Index for real queries (lookup by run_id/user_id/state/created_at). Verify with `EXPLAIN` for critical paths; avoid premature indexes.
- Prefer explicit nullable mapping: `NULL` means "unknown/not set", not empty string sentinel. Keep mapping aligned with `../http-frametrace-specs/docs/data-mappings/*`.
- Store only sanitized/canonical data required by specs; do not persist secrets or raw sensitive capture payloads.
- Handle connection lifecycle: configure pool limits/timeouts; close rows; handle `sql.ErrNoRows`/`pgx.ErrNoRows` deliberately.
