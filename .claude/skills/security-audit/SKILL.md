---
name: security-audit
description: Audit backend code/changes for security and privacy risks. Use before merging auth, input, runtime, logging, or export changes.
---

# Backend Security Audit

1. Read spec baseline: `../http-frametrace-specs/docs/engineering/security-and-privacy.md`, relevant FRs (auth/config/run/capture), ADR-0005/0006/0007.
2. Check authn/authz: OIDC flow, session cookies, ownership checks, 401/403/404 behavior per policy.
3. Check input/runtime: schema allowlist validation, no arbitrary commands/images/targets, safe Docker args, least privilege.
4. Check data handling: sanitization before store/return/export; no raw traces/secrets/tokens/private keys/sensitive headers in logs or responses.
5. Check reliability/security edges: timeouts, cancellation/cleanup, idempotency abuse, error leakage.
6. Report findings with severity, evidence (`file:line`), impacted spec ID, and concrete fix.
