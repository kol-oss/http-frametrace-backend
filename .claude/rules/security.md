# Security Rules (Backend)

- Follow specs: `../http-frametrace-specs/docs/engineering/security-and-privacy.md` (ENG-SEC-01..08), auth/run/capture FRs, and ADR-0005/0006/0007.
- Auth: OIDC only (Google/GitHub). No local passwords. Validate provider identity/token claims via trusted OIDC/client libraries; never hand-roll JWT/OAuth crypto.
- Sessions/cookies: `HttpOnly`, `Secure` (except explicit local non-HTTPS dev override documented), `SameSite=Lax` or stricter. CSRF-protect state-changing cookie-auth endpoints.
- Authorization: every protected resource access must enforce authenticated user ownership; default to 404 for hidden resources where policy requires.
- Input validation: schema-validate and allowlist simulation config (protocol/profile/network/duration). Reject unknown fields, out-of-range values, arbitrary image names/commands/external targets.
- Secrets: never log or persist tokens, session secrets, private keys, raw auth headers, or `.env` contents. Use env/secret mounts; do not commit secrets.
- Capture safety: sanitize traces before storage/return; never expose raw traces to frontend. Exports contain only canonical sanitized fields.
- Docker/runtime: least-privilege Docker access; runner containers get no host secrets, no unnecessary mounts/capabilities. Clean up on success/failure/timeout/cancel.
- Errors: return stable sanitized error codes/messages; keep internal details in logs with request/run correlation IDs.
