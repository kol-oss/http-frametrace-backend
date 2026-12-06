---
name: spec-delta
description: Check whether a backend change needs a spec update before implementation. Use before non-trivial behavior/API/schema/runtime changes.
---

# Spec Delta Check

1. Identify the requested change and affected backend area.
2. Locate canonical specs in `../http-frametrace-specs/docs/` (FR/AC, cross-cutting, OpenAPI/schema, data mapping, ADR, NFR).
3. Classify:
   - **Spec-aligned**: existing spec clearly covers the change.
   - **Spec gap/conflict**: spec is missing, ambiguous, or contradicts request.
   - **Spec-changing**: request intentionally changes behavior/contract.
4. For gap/conflict/spec-changing: list exact spec files/IDs to add/update and required traceability updates. Do not implement guessed behavior.
5. Output: classification, impacted spec IDs/files, required delta summary, and "safe to implement now?" (yes/no).
