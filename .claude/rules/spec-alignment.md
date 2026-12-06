# Spec Alignment (Backend)

- Canonical specs live in `../http-frametrace-specs/`. Treat specs as authoritative; backend code is an implementation.
- Before non-trivial work, identify relevant spec IDs (FR/AC/NFR/ADR) and the owning doc in `../http-frametrace-specs/docs/index.md`.
- For behavior/API/schema/data changes, check: backend FR, `functional-requirements/cross-cutting.md`, `contracts/openapi.yaml`, relevant JSON schema, relevant data-mapping, and ADRs.
- If a required fact is missing, ambiguous, or conflicts with code, do not invent behavior. Report the gap and propose a spec delta in `http-frametrace-specs`.
- Do not copy normative spec text into code comments, tests names as "spec", or docs here; reference stable IDs/paths.
- Keep implementation traceable: commit/PR/summary should mention affected spec IDs when applicable.
