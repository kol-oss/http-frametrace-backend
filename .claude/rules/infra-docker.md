---
paths:
  - "Dockerfile*"
  - "docker-compose*.yml"
  - "docker-compose*.yaml"
  - "compose*.yml"
  - "compose*.yaml"
  - ".dockerignore"
  - "**/docker/**"
  - "**/*docker*"
---

# Docker / Runtime Rules

- Follow ADR-0002/0007 and backend run-orchestration FRs. Runtime must work on local Windows+Docker Desktop and Linux.
- Use Docker Compose for local dev dependencies (Postgres, Redis, backend, optional runner components) with explicit service names, healthchecks, and deterministic ports/env.
- Least privilege: do not run containers as root unless required; do not mount Docker socket into untrusted containers; do not mount host secrets into runner containers.
- Build images reproducibly: pinned/base-versioned images where practical, multi-stage builds for Go binaries, small runtime image, `.dockerignore` excludes secrets/build junk.
- Configuration via environment variables; provide `.env.example` (no real secrets). Validate required env at startup.
- Cleanup is mandatory: stop/remove run-scoped containers/networks/volumes/temp artifacts on success, failure, timeout, and cancellation paths.
- Log container/run IDs and state transitions for observability, but never log secrets or raw sensitive traffic.
- Keep simulation network shaping/capture isolated to run-scoped resources; never target external arbitrary hosts.
