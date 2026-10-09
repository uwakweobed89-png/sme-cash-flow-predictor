# Changelog

## 2026-10-09
- M1 Task 8: added internal/server/integration_test.go, end-to-end proof through the real HTTP stack and a real Postgres: stranger 404 on every route, viewer writes 403 with denied audit rows, concurrent last-owner removal, soft-delete 404 on every route, duplicate member 409, malformed and oversized bodies. Tests only; no new dependencies.
- M1 Task 7 fix: service-level denials (ErrForbidden, ErrOwnerOnly, ErrSelfRoleChange, ErrLastOwner) on state-changing requests now write one denied audit row from the handler, outside the rolled-back transaction; 404, 409 and 400 outcomes write none, and a failed audit write is logged and still returns the same status. Added a chi.Walk test proving every {business_id} route needs authn and returns the uniform 404 to strangers.
- M1 Task 7: added authz.Require middleware and business HTTP handlers (/api/v1/businesses and members), wired into the server behind the bearer middleware, and main now runs migrations and builds the JWKS verifier. Strangers, missing and malformed business ids all return the same 404; a member lacking the role gets 403 and a denied audit row on writes (an audit failure is logged and still returns 403); invalid roles return 400; every service sentinel is mapped and unexpected errors return a generic 500. No new dependencies.
- M1 Task 6: added internal/business (businesses, members, change rules) and authz.ErrNoMembership. Caller role is re-read under row lock inside each transaction (handler-supplied role is ignored), owner rows are locked in one user_id-ordered statement so concurrent owner removals or demotions cannot leave zero owners, soft-deleted businesses behave as not found, unexpected errors surface only as ErrInternal. No new dependencies.
- M1 Task 5: added internal/audit writer (works with pool or pgx.Tx, result must be allowed or denied) and httpx.DecodeJSON (unknown fields, trailing data, null and empty bodies rejected, 1 MiB cap) with WriteDecodeError (413 or 400 fixed-message envelope). No new dependencies.
- M1 Task 4: added authn bearer middleware (exactly one `Bearer <token>` header, case-sensitive scheme, single space; generic 401 envelope for every failure; server log carries request id and a fixed reason class only, never the token). No new dependencies.
- M1 Task 3: added internal/authn JWT verifier (ES256 pinned, aud authenticated, issuer, exp required, uuid sub, single opaque ErrInvalidToken) and internal/testutil issuer. Dependencies: golang-jwt/jwt v5.3.1, MicahParks/keyfunc v3.8.2, google/uuid v1.6.0.
- M1 Task 2: added internal/authz role/action matrix (28 actions, default deny, ParseRole). Matches architecture section 9 (26 rows) and section 19 (use_chatbot, view_charts). No new dependencies.
- M1 Task 1: added core schema (businesses, memberships, audit_events), goose migration runner, WithTx helper. audit_events is append-only (UPDATE, DELETE, TRUNCATE blocked by DB triggers). Dependency: goose v3.28.0 (pgx stdlib is part of pgx v5.11.0).
- Review fixes: redacted Config formatting, fixed-message DB URL parse error, fatal error logged once, CI token read-only (see docs/SECURITY_LOG.md).
- M0 complete: added api entry point (config validation, bounded DB connect, graceful shutdown), .env.example, and GitHub Actions CI (actions/checkout v7, actions/setup-go v7).
- Added router with /healthz and /readyz (2s DB ping timeout, 503 envelope), pgx pool, and testcontainers helper. Dependencies: chi v5.3.2, pgx v5.11.0, testcontainers-go v0.44.0 (+ modules/postgres v0.44.0).

## 2026-10-08
- Added detailed M0 and M1 implementation plans; moved the Flutter install from M0 to M6 in the roadmap.
- Added the vertical-slice roadmap (milestones M0-M7) under docs/superpowers/plans/.
- Added architecture section 19 (AI features): three lanes, grounded-context and numeric-check guardrails, prompt-injection and CBN data-disclosure notes, phasing.
- Added `docs/MASTER_ARCHITECTURE.md` with the agreed architecture, plus fixes: job lease and reaper, UUID
  ids, one currency per business, provider gateway as a module, and a reduced free-tier MVP section.
- Added handoff files: AGENTS.md, PROJECT_CONTEXT.md, PROJECT_STATUS.md, TODO.md, CHANGELOG.md.
