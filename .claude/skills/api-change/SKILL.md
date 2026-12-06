---
name: api-change
description: Implement or review a backend API change against canonical OpenAPI/schemas. Use for endpoint, request/response, auth, or error-shape work.
---

# API Change Workflow

1. Read canonical contract: `../http-frametrace-specs/docs/contracts/openapi.yaml`, relevant schemas, data mappings, and FR/AC.
2. Confirm endpoint behavior: method/path, auth, ownership, request validation, success/error statuses, idempotency.
3. Implement at transport boundary: DTOs/validation mapping/errors; keep domain logic separate.
4. Enforce conventions (ENG-API/ENG-SEC): `/api/v1`, snake_case JSON, ISO-8601 UTC, canonical error shape, no secrets/raw traces.
5. Tests: handler/contract tests for valid input, validation errors, auth/ownership, conflict/not-found, and response shape.
6. Report: spec IDs, contract/mapping impact, and any spec delta needed.
