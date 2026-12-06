# Backend Architecture Rules

- Follow specs/ADRs as canonical architecture decisions (especially ADR-0001..0008 and `docs/architecture/*` in specs repo).
- Prefer a simple layered layout as code grows (adjust names to actual repo, but keep boundaries):
  - `cmd/<app>/` — process entrypoints/wiring only.
  - `internal/domain/` — core entities/value objects/state rules (no DB/HTTP/Docker/Redis imports).
  - `internal/app/` (or `usecase/`) — orchestration/business flows, transactions boundaries, ports/interfaces.
  - `internal/transport/http/` — handlers, request/response DTOs, validation mapping, auth middleware.
  - `internal/infra/...` — Postgres, Redis, Docker runtime, OIDC, clock/id providers, external adapters.
- Dependency direction points inward: transport/infra depend on app/domain; domain depends on stdlib only (or minimal shared types).
- Keep generated/contract types separate from domain when shapes diverge; map explicitly at boundaries.
- State machines (run lifecycle) must have one authoritative implementation with tested transitions matching FR-SIM-003/FR-SIM-004.
- External side effects (DB writes, queue enqueue, Docker start/stop, network calls) happen behind interfaces owned by app/use-cases where test seams are needed.
- Do not add a service/framework abstraction without a concrete need from specs or tests.
