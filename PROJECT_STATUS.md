# Project Status

Last updated: 2026-10-09

## State
M0 and M1 (identity, businesses, authz, audit, rate limiting) are MERGED into master (fast-forward) and PUSHED to origin on 2026-10-09 (head 6c89d0e), at the owner's explicit request. The real-token check below was NOT run before merging, so it is still outstanding and the auth path against a real Supabase token remains unverified. CI has not yet been confirmed on GitHub. Next: owner runs the real-token check, signs off the open decisions, then M2.

## Decisions (2026-10-08)
- MVP uses the reduced free-tier stack (see `PROJECT_CONTEXT.md` and architecture section 14.1).
- Neon kept (owner's choice) even though Supabase Postgres could replace it.
- Redis and TimescaleDB deferred, not dropped.
- Mono sandbox plus Render free tier confirmed as the starting point.
- AI lanes decided: Lane 3 charts in MVP, Lane 2 chatbot in Phase 2 (called from Go, demo data only), Lane 1 ML later in one shared Python service (architecture section 19).
- Architecture doc fixes applied: job lease and reaper, UUID ids, removed the stray chat section.

## Testing status
Verified (run 2026-10-09 on this machine, Go 1.27.0, Docker Desktop):
- `go vet ./...` clean. `go test -count=1 ./...`: every package ok, including the Docker Postgres tests (audit, authn, authz, business, config, db, httpx, ratelimit, server). One flake: the first full run failed the three internal/audit tests with "rootless Docker is not supported on Windows, failed to create Docker provider"; the same package passed on its own re-run (ok, 24.8s). Cause not investigated; treat as a Docker Desktop startup flake, unconfirmed.
- 10 end-to-end authz tests through the real JWT middleware and a real Postgres, with mutation proofs (5 mutations bite).
- Concurrent last-owner removal race over HTTP; chi.Walk test that every `{business_id}` route needs authn and returns the uniform 404 to strangers.
- Whole-branch hostile review (Fix first) then a scoped re-review: all findings addressed (see docs/SECURITY_LOG.md).
- Observed by reading the public JWKS URL of the project (https://lvuqvtcxnwneuzhcwqjy.supabase.co): it publishes one ES256 (P-256) key. No keys or tokens are held.

NOT verified:
- The real Supabase token check (plan Task 8 Step 4) was NOT run. It needs a real user token the controller must not obtain. It is an owner task and a MERGE GATE (steps below). The JWKS verifier is tested only against an httptest JWKS.
- CI has never run on GitHub (workflow YAML parses only).
- Neon was never tested (pooled endpoint with pgx prepared statements, cold start).
- Render's X-Forwarded-For behaviour is unverified, so TRUST_PROXY stays false (one shared failed-auth bucket of 60/min behind a proxy; valid tokens unaffected).
- Boot: the API fails to start if the JWKS endpoint is unreachable, and boot can take over a minute (60s migrate timeout plus the JWKS fetch). Check Render's boot deadline before deploying.
- Token revocation: verification is stateless, so banned or deleted users stay valid until token expiry (about 1 hour).

## Owner decisions still open
- Sign-off on the three member-change invariants (owner-only owner changes, no self role change, last owner protected). The controller treated them as approved when the owner said "continue to M1"; rework in internal/business if the owner disagrees.
- Sign-off on admin power: an admin can demote or remove any non-owner, including other admins (the architecture matrix allows change_member_role and remove_member for admin).
- Member add is by user_id (Decision 3), accepted as written.

## Owner steps: real-token check (merge gate)
Never paste a token or key into a file or chat. Use shell variables only; the app does not read .env.
1. In a shell, from the repo worktree: `export DATABASE_URL='<your Neon direct URL>'` and `export SUPABASE_URL='https://lvuqvtcxnwneuzhcwqjy.supabase.co'`. Leave TRUST_PROXY unset.
2. `go run ./cmd/api`. Expect migrations to run, then the server listening on :8080. If it exits, the message names the problem (JWKS unreachable, bad URL) without echoing the DSN.
3. Create or sign in a test user (Supabase dashboard, Authentication, Users; or the auth API) and copy its access token: `read -rs TOKEN` then paste (not echoed), `export TOKEN`.
4. `curl -s -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/me`. Expect `{"data":{"user_id":"<uuid>"},...}` where the uuid is the user's id in the dashboard.
5. Same call with the last character of the token changed: `curl -si -H "Authorization: Bearer ${TOKEN%?}x" localhost:8080/api/v1/me`. Expect HTTP 401 with error code `unauthorized`.
6. `curl -si -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"name":"My Shop"}' localhost:8080/api/v1/businesses`. Expect 201 with the new business.
7. Optional: `curl -s -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/businesses` lists it; `unset TOKEN` when done.
Record the result in this file. If step 4 returns 401, the token may be from a project with a different signing key or an anonymous user (rejected on purpose).

## Unverified
- Whether Mono will approve a forecasting app for live data.
- Mono sandbox coverage of business-account transaction data.
- Current Render and Neon free-tier limits at deploy time.

- Which LLM provider to use for the Phase 2 chatbot. Gemini's free tier states inputs are used to improve Google's products (checked 2026-10-08); Groq and OpenRouter have free tiers but their data terms were not verified.

## Prototype review (2026-10-08)
The AI Studio export is a React/Vite web prototype with hardcoded charts, an in-memory Express server, no real auth, and a demo-only forecast engine (has a use-before-declare bug at line 197). Keep: screen flows, product ideas, brand art, chart intent, Lane 2 prompts. Discard: data layer and forecast engine. Not run; UI only partially read.

## Plans written (2026-10-08, awaiting owner review)
- `docs/superpowers/plans/2026-10-08-m0-skeleton.md` and `...-m1-identity-businesses-authz.md`. Code in them is uncompiled (Go not installed yet); each third-party API is flagged for a `go doc` check.
- M1 member-change invariants: see Owner decisions still open. Supabase signing key resolved 2026-10-09 (one ES256 key in the JWKS).
- Platforms wanted: Android and iOS. Android first.
- Installed VS Code extension Mobile Preview (lirobi.phone-preview 3.1.10) can frame the Flutter web build for layout checks; not a replacement for native testing.

## Next action
1. Owner runs the real-token check above and records the result (merge gate).
2. Confirm CI on GitHub for the pushed master (6c89d0e); M0 and M1 are already merged and pushed.
3. Owner signs off the member-change invariants and admin power.
4. Then M2 per the roadmap. Open follow-ups are in TODO.md.
