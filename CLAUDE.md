# http-frametrace-backend

Backend (Go) for the `http-frametrace` platform.

## Source of truth (specifications)

This repository implements behavior defined in the sibling specs repository:
- Local path (expected): `../http-frametrace-specs/`
- Canonical repo: `https://github.com/kol-oss/http-frametrace-specs`

Before changing behavior, APIs, data models, simulation/runtime logic, or security handling:
1. Read the relevant spec in `../http-frametrace-specs/docs/index.md` and linked documents.
2. Use stable spec IDs (FR/AC/NFR/ADR) when discussing or implementing changes.
3. Do not copy normative product requirements/contracts into this repo; link to spec IDs/files in the specs repo.
4. If code and specs conflict, or a required fact is missing, report the conflict/gap and propose a spec delta in `http-frametrace-specs` first (do not invent behavior).

Key spec areas for backend work:
- Product/scope: `../http-frametrace-specs/docs/product/`
- Backend FRs: `../http-frametrace-specs/docs/functional-requirements/backend/`
- Cross-cutting FRs: `../http-frametrace-specs/docs/functional-requirements/cross-cutting.md`
- API contract: `../http-frametrace-specs/docs/contracts/openapi.yaml`
- Schemas/mappings: `../http-frametrace-specs/docs/contracts/schemas/`, `../http-frametrace-specs/docs/data-mappings/`
- Architecture/NFRs/ADRs: `../http-frametrace-specs/docs/architecture/`
- Engineering standards: `../http-frametrace-specs/docs/engineering/`

## Repo-local instructions

- This file is the entrypoint for repo-level agent instructions.
- If this repo adds `.claude/rules/`, `.claude/skills/`, or `.claude/agents/`, those are repo-local and must complement (not override) canonical specs.
- Keep repo-local rules focused on backend implementation concerns (structure, tooling, tests, code style, local dev). Product/contract decisions belong in `http-frametrace-specs`.
