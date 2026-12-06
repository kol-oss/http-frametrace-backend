---
paths:
  - "**/*_test.go"
  - "**/test/**"
  - "**/tests/**"
---

# Testing Rules (Go Backend)

- Follow `../http-frametrace-specs/docs/engineering/testing-strategy.md` (ENG-TEST-01..07) and relevant FR acceptance criteria.
- Prefer table-driven unit tests for validation/state machines/normalization/sanitization/metrics. Cover boundary and failure cases, not just happy path.
- Tests must be deterministic: control time, IDs, randomness, and external dependencies via interfaces/fakes.
- Use `t.Context()` / context with timeout for IO-bound tests; avoid sleeps for synchronization (use channels/waits/polling with deadline).
- Keep unit tests fast and isolated (no real Docker/DB/Redis/network unless explicitly integration-tagged).
- Integration tests (DB/Redis/Docker) must be explicit (`//go:build integration` or env guard), clean up resources, and be safe to rerun.
- Assert behavior/contracts, not internal implementation details. For API handlers, assert status, error shape, and canonical JSON fields.
- Run relevant checks before finishing: `gofmt`/`goimports`, `go test ./...` (and `-race` for concurrency packages), plus integration/contract checks when affected.
