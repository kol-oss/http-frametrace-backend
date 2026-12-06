---
name: db-migration
description: Design and implement a PostgreSQL schema/migration change safely. Use for new tables, columns, constraints, indexes, or data backfills.
---

# DB Migration Workflow

1. Read relevant spec/data mapping (`../http-frametrace-specs/docs/data-mappings/*`, FRs/ADRs) before changing schema.
2. Plan migration: purpose, forward SQL, rollback policy, compatibility with existing code/data, deployment order.
3. Encode invariants in DB where appropriate: PK/FK/UNIQUE/NOT NULL/CHECK, indexes for real query paths.
4. Keep SQL parameterized; use transactions for multi-step state changes; use atomic claim/update patterns for run-queue state.
5. Update repository/store code and mapping docs impact; handle NULLs explicitly.
6. Verify: migration up on clean DB, migration on existing DB (if applicable), tests for constraints/state transitions, `go test` for affected packages.
7. Report: migration name/purpose, spec IDs/mapping impact, risks/rollback notes.
