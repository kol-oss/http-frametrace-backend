---
paths:
  - "internal/transport/**"
  - "internal/http/**"
  - "api/**"
  - "cmd/**"
  - "**/*handler*.go"
  - "**/*router*.go"
---

# API & Contract Rules

- Treat `../http-frametrace-specs/docs/contracts/openapi.yaml` and `../http-frametrace-specs/docs/contracts/schemas/*.schema.json` as canonical.
- Endpoints must be versioned under `/api/v1`; resource names plural; JSON fields `snake_case`; timestamps ISO-8601 UTC (ENG-API-01..04).
- Error responses must use the canonical error shape (`error.code`, `error.message`, optional `details`, `request_id`) (ENG-API-05).
- Map outcomes to spec'd statuses: validation -> 400 with field details; unauthenticated -> 401; ownership/resource-hidden -> 404 or endpoint policy; state conflict (active run/cancel not allowed) -> 409 (ENG-API-06..08).
- Run-creating endpoints must accept optional `idempotency_key` (ENG-API-09) and implement safe retry behavior.
- Validate input at the boundary using schema-aligned rules; reject unknown/unsafe fields where contract requires.
- Do not expose raw capture data, secrets, or internal infrastructure errors to clients (ENG-SEC-05/06). Return sanitized, stable error codes.
- When implementation requires a contract change, update specs first (OpenAPI/schema/mapping + FR/AC + traceability) before code.
