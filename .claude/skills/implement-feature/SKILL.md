---
name: implement-feature
description: Implement a backend feature in a spec-driven way. Use when asked to add/change backend behavior, API, data model, queue, or runtime logic.
---

# Implement Backend Feature

Use this workflow for non-trivial backend changes.

## Inputs to confirm
- Requested behavior / user-visible outcome.
- Affected area (auth, simulation config, run lifecycle, capture, metrics, API, DB, Redis, Docker).
- Relevant spec IDs (FR/AC/NFR/ADR). If unknown, find them first.

## Workflow
1. **Read specs first** (canonical): `../http-frametrace-specs/docs/index.md`, then relevant backend FR, `cross-cutting.md`, contracts/schemas/mappings, ADRs, engineering standards.
2. **Spec delta gate**: if the request is missing/conflicting/changes behavior, stop coding and draft a spec delta in `http-frametrace-specs` (FR/AC/contract/schema/mapping/ADR/traceability as needed). Do not invent behavior.
3. **Plan**: list files/packages to change, state transitions, data/contract impact, and tests. Keep scope minimal.
4. **Implement**: follow `.claude/rules/*` (Go style, architecture, API, security, Postgres, Redis, Docker). Keep boundaries clean.
5. **Verify**: run `gofmt`/`goimports` and relevant tests (`go test ./...`, `go test -race` for concurrency-sensitive code, integration tests when affected). If something cannot run, say so explicitly.
6. **Report**: summarize what changed, spec IDs satisfied, contract/mapping impact, tests run, and any remaining gaps/risks.

## Output checklist
- Spec IDs covered / delta required.
- Files changed.
- Behavior/contract notes.
- Verification commands and results.
- Open risks or manual checks.
