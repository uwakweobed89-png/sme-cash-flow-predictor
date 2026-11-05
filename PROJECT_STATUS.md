# Project Status

Last updated: 2026-10-31

## State
M0 and M1 (identity, businesses, authz, audit, rate limiting) are MERGED into master (fast-forward) and PUSHED to origin on 2026-10-09 (head 6c89d0e), at the owner's explicit request. The real-token check below was NOT run before merging, so it is still outstanding and the auth path against a real Supabase token remains unverified. CI has not yet been confirmed on GitHub. The owner ran the real-token check and a Neon boot on 2026-10-09 (see Real-token and Neon check result). Next: confirm CI on GitHub, then M2.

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
- Real Supabase token check: DONE by the owner on 2026-10-09 (see the result section). Not covered: anonymous-user rejection, token expiry and refresh, a token from another project.
- CI: verified, the `ci` workflow succeeded on the pushed master commits 434aea9 and 6c89d0e (gh run list, 2026-10-09).
- Neon: direct endpoint verified 2026-10-09 (see result section). `/readyz` returned 200 twice (second call cached) against Neon on 2026-10-09, boot in about 7s with no migrations to run, but the URL used did NOT contain `-pooler`, so that run was the direct endpoint (or the host form is unknown). Pooled endpoint (host with -pooler, script printed `endpoint: POOLED`) also booted in about 7s, goose connected and found nothing to run, and `/readyz` returned 200. That covers connect, ping and the migration version query only; no parameterised query (business create or list, which use prepared statements) was run through the pooler. Still untested: parameterised queries via the pooled endpoint, cold start after suspend.
- Render's X-Forwarded-For behaviour is unverified, so TRUST_PROXY stays false (one shared failed-auth bucket of 60/min behind a proxy; valid tokens unaffected).
- Boot: the API fails to start if the JWKS endpoint is unreachable, and boot can take over a minute (60s migrate timeout plus the JWKS fetch). Check Render's boot deadline before deploying.
- Token revocation: verification is stateless, so banned or deleted users stay valid until token expiry (about 1 hour).

## Owner decisions still open
- Member-change invariants (owner-only owner changes, no self role change, last owner protected): APPROVED by the owner on 2026-10-09.
- Admin power (an admin can demote or remove any non-owner, including other admins): owner chose to KEEP AS IS on 2026-10-09.
- Member add is by user_id (Decision 3), accepted as written.

## Owner steps: real-token check (merge gate)
Never paste a token or key into a file or chat. Use shell variables only; the app does not read .env.
1. In a shell, from the repo worktree: `export DATABASE_URL='<your Neon direct URL>'` and `export SUPABASE_URL='https://lvuqvtcxnwneuzhcwqjy.supabase.co'`. Leave TRUST_PROXY unset.
2. `go run ./cmd/api`. Expect migrations to run, then the server listening on :8080. If it exits, the message names the problem (JWKS unreachable, bad URL) without echoing the DSN.
3. Create or sign in a test user (Supabase dashboard, Authentication, Users; or the auth API) and copy its access token: `read -rs TOKEN` then paste (not echoed), `export TOKEN`.
4. `curl -s -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/me`. Expect `{"data":{"user_id":"<uuid>"},...}` where the uuid is the user's id in the dashboard.
5. Same call with the FIRST character of the signature changed (not the last: the last base64url character of a 64-byte ES256 signature carries two unused bits, so changing it can decode to identical bytes and the token stays valid). Expect HTTP 401 with error code `unauthorized`.
6. `curl -si -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"name":"My Shop"}' localhost:8080/api/v1/businesses`. Expect 201 with the new business.
7. Optional: `curl -s -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/businesses` lists it; `unset TOKEN` when done.
Record the result in this file. If step 4 returns 401, the token may be from a project with a different signing key or an anonymous user (rejected on purpose).

## Real-token and Neon check result (owner, 2026-10-09, observed from pasted terminal output)
- Boot against Neon: `go run ./cmd/api` ran migration 00001 in 2.86s (first boot took about 10s end to end), then a second boot reported "no migrations to run, current version: 1". The DSN was entered with `read -rs`; whether it was the direct or pooled endpoint was not stated.
- `GET /healthz` returned 200. `/readyz` was not called.
- A real Supabase password-grant token (794 chars) on `GET /api/v1/me` returned 200 with a user_id. `POST /api/v1/businesses` returned 201 (currency NGN) and `GET /api/v1/businesses` listed it, so writes and reads work through Neon.
- Rejections: a token with the first signature character changed returned 401 `unauthorized`; a hand-forged token with a fake signature returned 401. Both logged `reason=invalid_token`.
- Plan step 5 as written (change the LAST character) returned 200, twice. This is not a verifier hole: the last base64url character of an 86-character ES256 signature has two unused bits, and the decoder ignores them, so the signature bytes were unchanged. The step is fixed above. Not independently confirmed by decoding the bytes.
- Later in the same run the JWKS refresh logged "no such host" (19:30, after the process had been up for hours). The verifier kept serving from cached keys as far as the output shows; no request was made after the failure in that run. A new test (internal/authn/jwks_outage_test.go, passes) shows against a fake JWKS server that during an outage a cached key still verifies and an unknown kid is rejected; the failed refresh was logged in the test run, so the outage path was exercised. Real Supabase behaviour after a long outage is still not observed. Likely a local network or sleep event; cause not investigated.
- The test user was a real project user created for this check; its id appeared in the pasted output.

## Unverified
- Whether Mono will approve a forecasting app for live data.
- Mono sandbox coverage of business-account transaction data.
- Current Render and Neon free-tier limits at deploy time.

- Which LLM provider to use for the Phase 2 chatbot. Gemini's free tier states inputs are used to improve Google's products (checked 2026-10-08); Groq and OpenRouter have free tiers but their data terms were not verified.

## Third review fixes (2026-10-22)
- A Sonnet reviewer ran a third pass; 3 bugs and 1 quota gap were confirmed (details in docs/SECURITY_LOG.md). Fixed and committed on master: 9a1bdc7 (parser), 7804592 (authz log), 8f291be (per-user row ceiling). NOT pushed.
- Verified 2026-10-22: `go vet ./...`, `go build ./...` and `go test -count=1 -p 2 ./...` all passed on this machine with Docker running. The fixes have not been re-reviewed by an agent, and F5's test was not mutation-checked.
- Known gaps: "Opening balance for Sept" still imports; the three unfixed hypotheses in the security log; real bank CSVs still untested. The 500,000 per-user figure is my default, not an owner decision.
- M3: Mono signup needs a work email, so the owner cannot register. Plan: build the queue and a labelled fake provider first, defer the Mono adapter. Not started.

## Prototype review (2026-10-08)
The AI Studio export is a React/Vite web prototype with hardcoded charts, an in-memory Express server, no real auth, and a demo-only forecast engine (has a use-before-declare bug at line 197). Keep: screen flows, product ideas, brand art, chart intent, Lane 2 prompts. Discard: data layer and forecast engine. Not run; UI only partially read.

## Plans written (2026-10-08, awaiting owner review)
- `docs/superpowers/plans/2026-10-08-m0-skeleton.md` and `...-m1-identity-businesses-authz.md`. Code in them is uncompiled (Go not installed yet); each third-party API is flagged for a `go doc` check.
- M1 member-change invariants: see Owner decisions still open. Supabase signing key resolved 2026-10-09 (one ES256 key in the JWKS).
- Platforms wanted: Android and iOS. Android first.
- Installed VS Code extension Mobile Preview (lirobi.phone-preview 3.1.10) can frame the Flutter web build for layout checks; not a replacement for native testing.

## Next action
0. Cold start after Neon suspend is still untested: idle about 5 minutes, sign in again, list businesses, note the latency.
1. (Done 2026-10-09) real-token check; see the result section.
2. (Done) CI confirmed on GitHub for the pushed master commits.
3. (Done 2026-10-09) Owner approved the member-change invariants and kept admin power as is.
4. M2 (ledger and CSV import) per the roadmap. Open follow-ups are in TODO.md.

## Pooled query check result (owner, 2026-10-13, observed from pasted terminal output)
- With DATABASE_URL set via `read -rs` (owner was told to use the Neon string with Connection pooling on), the API booted and listened on :8080. A real password-grant token (795 chars) on `GET /api/v1/me` returned 200. `POST /api/v1/businesses` returned 201 and `GET /api/v1/businesses` listed it, so parameterised queries (prepared statements) work in that run.
- Pooled endpoint confirmed afterwards: in the API's shell `DATABASE_URL` was 150 characters and `grep -c -- -pooler` returned 1 (observed from pasted output, URL not shown). So the 201 and list above ran through the pooler. Caveat: the variable was checked after the run, in the same shell, not logged by the app.
- Earlier failures on 2026-10-09 and in the first attempt today were caused by pasting a multi-line block after `read -rs TOKEN`, which consumed the next pasted line as the token, plus a sign-in with wrong credentials. Not an API or Neon fault.
- A test business named "Pooled Check" now exists in the Neon database.

## M2 progress (branch m2-ledger, 2026-10-14)
- Tasks 1-8 of docs/superpowers/plans/2026-10-09-m2-ledger-csv-import.md are committed (task 8: 3d98ec7, idempotent CSV import). Tasks 9 (HTTP handlers, route wiring) and 10 (end-to-end isolation, hostile upload, docs, reviewer pass) remain.
- Verified 2026-10-14: gofmt and go vet clean on internal/ledger; `go test -count=1 ./internal/ledger/` passes against Docker Postgres; the Concurrent and Opposite import tests passed with -count=10. Other packages were not re-run this session.
- Fixed a wrong test expectation in TestOverlappingStatementsUnion (balance is kobo, CSV amounts are naira). Service code was unchanged.
- Docker Desktop was not running at session start; every DB test failed with "rootless Docker is not supported on Windows" until it was started. This is the likely cause of the earlier "flake" noted above; start Docker Desktop before running tests.
- Not yet run: the reviewer pass (hostile review and security pass) required before M2 is called done.

## M2 update (2026-10-14, later)
- Tasks 9 and 10 committed (e19cc5d, b3876c5, dea6df2). All 12 new end-to-end tests pass. Full `go test ./...` passed except internal/server TestUserLimitKeysOnVerifiedUserNotIP, a timing flake (see TODO.md; not confirmed on master).
- The whole-branch reviewer pass RAN and found 8 confirmed issues, logged OPEN in docs/SECURITY_LOG.md (F1 to F8). F1 (debits imported as income when a DR/CR column sits beside an unsigned Amount) and F7 (concurrent imports can overflow a balance and break the account list) are the serious ones. None are fixed. M2 must NOT be merged until at least F1, F2, F3, F6 and F7 are fixed and re-verified.
- Still unverified: the real-bank CSV shapes (Owner Decision 6), Render timeouts for large uploads.

## M2 review fixes (2026-10-14, latest)
- F1, F2, F3, F4 (ledger only), F6, F7, F8 are fixed, test-first, and committed. F3 and F7 tests were mutation-checked (they fail without the fix); F4 and F6 tests were not. Full `go vet ./... && go build ./... && go test -count=1 -p 2 ./...` passed on 2026-10-14 (the earlier flaky rate-limit test passed this time).
- NOT done: F5 (per-business row and import quota, per-business slot fairness) waits for owner limits. F4 is still unfixed in internal/business. The reviewer agent has not re-reviewed the fixes. F1 only catches known direction header names.
- M2 is not ready to merge until the fixes are re-reviewed and the owner decides on F5.

## M2 second review wave (2026-10-14, latest)
- The re-review of the first fixes found 6 confirmed issues plus smaller items; all are fixed except the residuals listed in docs/SECURITY_LOG.md (second wave). Changes: separate upload permits so slow uploads cannot starve imports, value-based direction-column detection, a wider anchored balance-row pattern, an over-cap import refused before insert but still counted toward the hourly cap, migration 00003 (imports index), write deadline restarted after the body, 25s transaction timeout.
- Verified: see the full test run recorded below once it finishes. The upload-permit, over-cap and index tests were not mutation-checked; the earlier F3 and F7 ones were.
- Not verified: behaviour on a real Render deployment, real bank CSV shapes, multi-instance behaviour.
- A third reviewer pass has NOT been run on these latest changes.
- Businesses per user are capped at 10 (2026-10-14). The cap is not yet in the API docs for clients.

## M2 merged (2026-10-14)
- m2-ledger fast-forwarded into master and pushed to origin (head b94e19c) at the owner's request. The `ci` workflow succeeded on GitHub for that commit (gh run 38565370941).
- NOT done: M2 has never run against Neon (migrations 00002 and 00003 untested there), no real bank CSV has been tried, and the latest changes had no third reviewer pass.
- Next: owner steps to boot against Neon and import a CSV; send redacted real bank statements; create a Mono account before M3.

## M2 Neon check result (owner, 2026-10-14, observed from pasted terminal output)
- Against Neon with a real Supabase password-grant token (795 chars): create business and create account (201, opening and balance 0 NGN) worked; whether the DSN was the pooled endpoint was not stated.
- CSV import of the 3-row synthetic statement: rows_inserted 3, rows_duplicate 0, balance 79950050 kobo, warnings []. Two re-imports of the same file: rows_inserted 0, rows_duplicate 3, balance unchanged. So migrations 00002 and 00003 ran on Neon (the account call returned 201) and idempotent re-import works there.
- A first account call returned 404 because the BIZ variable still held a placeholder; not an API fault.
- Two businesses named "CSV Check" now exist (duplicate create) plus "Pooled Check"; the account "GTBank Main" holds the 3 test transactions.
- NOT yet checked: transaction read-back and pagination over HTTP on Neon, the 422 rejection response, a real bank CSV, and migration log lines (not pasted). stmt.csv sits untracked in the repo root; do not commit it.
- Later in the same check (owner, 2026-10-14, observed from pasted output): `GET /transactions?limit=2` on Neon returned 2 items newest first with amounts in kobo (-50000 and -45000000), categories airtime_data and payroll, and a next_cursor. A one-row file with date 31/02/2026 returned 422 `unprocessable` with one row error (line 2, column date, code invalid_date, value echoed) and no internal text. Not re-checked after the rejection: that the balance stayed 79950050 and that no import row was written (covered by automated tests, not observed on Neon).
- Still untested: a real bank CSV, the second page of transactions, cold start after Neon suspend.

## M3 state (2026-10-22, branch m3-jobs-sync, NOT pushed or merged)
- Built: jobs queue and worker, fake provider (mock), connections and manual sync, sync_provider handler, signed webhook, end-to-end test; review fixes committed in 65687cc.
- Verified 2026-10-22 with Docker running: `go build ./...`, `go vet ./...`, `go test -count=1 -p 2 ./...` all passed. One e2e expectation was corrected (audit rows 3, not 4: the second job resumes from the stored cursor and reads one page).
- NOT verified: `-race`; mutation checks of worker, webhook cap and revive tests; a re-review of 65687cc by an agent; the original reviewer report was not available so the log entry is reconstructed from the diff. No Mono adapter (signup needs a work email).
- Next: owner decides push and merge; optional second reviewer pass (Sonnet, not Opus).

## M3 merged (2026-10-22)
- m3-jobs-sync fast-forwarded into master and pushed (head 1011225) at the owner's request. The `ci` workflow succeeded on GitHub for 1011225 (gh run 39812694753).
- Second review (Sonnet) findings and fixes are in docs/SECURITY_LOG.md. Open gates before a real provider: bind external_ref through the provider's own auth flow, settle cursor semantics. Not run: `-race`, mutation checks of the new tests, a re-review of 161759e, M3 against Neon.

## M4 progress (2026-10-22, branch m4-forecast, NOT merged)
- Built and tested (pure Go, no Docker): internal/forecast (naive, baseline, backtest, seeded data) and cmd/backtest. `go vet` and `go test ./internal/forecast/` pass; report in docs/forecast-backtest.md. CORRECTED after review: the baseline beat naive, but a predict-zero benchmark scores about the same (the baseline is about 5 percent better on steady retail and worse on the volatile trader); do not rely on the earlier "beats naive" claim. Band coverage is off the nominal 80 percent. Invented data only; real data untested.
- Added later the same day: migration 00005 and internal/forecastrun (store a run, read the latest). Verified with Docker running: `go build`, `go vet`, `go test -count=1 -p 2 ./...` all pass. Mutation-checked: dropping the deleted-account filter and weakening run_forecast to view_forecast both fail tests; the idempotent re-run, immutability triggers and horizon checks were not mutation-checked.
- NOT done: explicit scheduled items, band calibration, a forecast route and run_forecast job, a reviewer pass (none run on M4), `-race`, Neon check of migration 00005. Not pushed or merged.
- Docker Desktop is running again (it had been quit on request); quit it when not testing.

## M4 forecast routes (2026-10-26, branch m4-forecast, NOT pushed or merged)
- Built POST /forecasts and GET /forecasts/latest (docs/API_FORECASTS.md). Full `go build`, `go vet`, `go test -count=1 -p 2 ./...` passed with Docker running. A reviewer pass on the route is next; merge only after the owner agrees. Rate limit of 10 a minute per user and the experimental flag are my choices, not owner decisions.

## M4 review fixes (2026-10-26, branch m4-forecast, NOT pushed or merged)
- Findings 1 to 5 fixed and committed; findings 6 to 8 and 10 (partly) fixed in e3f46e2; finding 9 and the erasure wiring are in TODO.md. Details and what was or was not mutation-checked: docs/SECURITY_LOG.md.
- Verified 2026-10-26 with Docker running: `go build ./...`, `go vet ./...`, `go test -count=1 -p 2 ./...` all passed on this machine.
- Honest model result: the baseline does NOT beat predict-zero on the seeded data (docs/forecast-backtest.md). The roadmap exit criterion is met only in the sense of saying so.
- Re-review ran (Sonnet, 2026-10-26); its fixes and the horizon list are committed. Owner approved: fixed horizons 7, 14, 30, 90, and my defaults (20 active days, 14 idle days, 500 runs). Next: the forecast route plan for owner review.
- NOT done (older note, partly superseded): reviewer re-check of these fixes, `-race`, Neon check of migration 00005, any forecast route, rate limit. Owner choices recorded: purge option A (2026-10-26). My defaults awaiting owner: 20 active days, 14 idle days, 500 runs per business.

## M4 run retention (2026-10-26, branch m4-forecast, NOT pushed or merged)
- Owner approved "prune, merge after". Built the prune rule and a daily run limit (see CHANGELOG). Tests in internal/forecastrun/retention_test.go; mutation-checked (age rule, newer-run rule, prune call, daily limit). Docs: docs/API_FORECASTS.md.
- NOT done: Neon check of migration 00005, `-race`, the daily limit tested over HTTP, a real bank CSV (owner chose to leave it). Merge to master only after the reviewer pass on this change and a green full suite.

## M4 review (2026-10-22, end of session)
- Sonnet reviewer ran on m4-forecast; 10 findings and several weak tests are logged in docs/SECURITY_LOG.md, NONE fixed. Worst: stored net_kobo and the balance band contradict each other (reproduced by the reviewer), the backtest has no trivial benchmarks, runs accept extra points after sealing, Latest ignores horizon, sparse data passes the 56-day gate.
- Do not merge m4-forecast and do not build the forecast route until findings 1 to 5 are fixed. The roadmap exit criterion ("baseline beats naive, or say honestly it does not") is NOT yet honestly met.
- Docker Desktop is running; quit it when done.

## M4 retention review fixes (2026-10-27, branch m4-forecast, NOT pushed or merged)
- A Sonnet reviewer ran on the retention change; the guard held, findings and fixes are in docs/SECURITY_LOG.md. Fixed: retention moved to migration 00006 (00005 restored to its commit), indexes and a set-based prune, `Retry-After` on the daily-limit 429, advisory lock taken before the insert.
- Verified 2026-10-27 with Docker running: `go test -count=1 ./internal/forecastrun/` passed after the fixes. Mutation-checked: removing the lock fails the concurrent-limit test, newest-first ordering fails the Retry-After test. The full suite result is recorded below once it finishes.
- NOT verified: migrations 00005 and 00006 on Neon, the upgrade path from a database that already ran 00005, prune cost on a large table, `-race`. Nothing is committed yet.

## M4 merged locally, M5 planned (2026-10-27)
- m4-forecast was fast-forwarded into local master (head a367b61 when merged) at the owner's request after a re-review with no blocking findings. NOT pushed to origin, so CI has not run on the M4 commits. Neon has not run migrations 00005 and 00006.
- M5 plan written: docs/superpowers/plans/2026-10-27-m5-alerts-charts-demo.md. Awaiting owner review. Owner decisions listed at the top of the plan (operating reserve column, run-as user for the job, demo route auth, edits to business code, accuracy chart honesty). Nothing built.
- Next action: owner reviews the M5 plan and picks an execution method; push master and confirm CI; check 00005 to 00006 on Neon.

## M5 built, awaiting final review (2026-10-27, branch m5-alerts-charts-demo, NOT pushed or merged)
- Built: migration 00007 and the operating reserve, the low_balance alert rule and evaluation, run_forecast and evaluate_danger_zone jobs chained after sync, alert routes, five chart routes, the demo business route, an empty-business sweep test with a route-walk coverage check, and docs/API_ALERTS_CHARTS.md. Charts and alerts are experimental: the baseline does not beat predict-zero (docs/forecast-backtest.md).
- Verified 2026-10-27 with Docker running: `go build ./...`, `go vet ./...` and `go test -count=1 -p 2 ./...` all passed (every package ok). `go test -race -count=1 ./internal/alerts/ ./internal/charts/ ./internal/forecastrun/` passed (gcc from msys64 mingw64 was on PATH; nothing installed). The sweep test was mutation-checked: removing one route from its table makes the walk assertion fail.
- NOT verified: Neon has never run migrations 00005, 00006 or 00007 (the 00005 to 00006 upgrade path is also untested); the final reviewer pass over the whole branch and its scoped re-review are pending (controller runs them); the owner check against Neon (Task 9 step 6) has not been done; `-race` on the other packages; no real bank data, so every chart and alert is built on generated or invented data.
- Deferred review minors are listed in TODO.md under "From the M5 task reviews".
- Next action: reviewer pass, fix findings test-first and log them in docs/SECURITY_LOG.md, owner check on Neon, then merge only on the owner's go-ahead.

## M5 fix wave (2026-10-29, branch m5-alerts-charts-demo, NOT pushed or merged)
- Committed 5fff4ae (after a1102ee): escalation reopens an acknowledged alert, an empty-points run no longer resolves an alert, lock relaxed. Logged in docs/SECURITY_LOG.md (reconstructed from the diff; the original reviewer report was not available).
- Verified 2026-10-29 with Docker running: `go build ./...`, `go vet ./...`, `go test -count=1 -p 2 ./...` all passed, every package ok.
- NOT verified: mutation checks of the two new alert tests; the scoped re-review of the fix wave (Sonnet, not run); migrations 00005 to 00007 on Neon; the owner check against Neon; `-race` on the new code; real bank data.
- Next action: scoped Sonnet re-review, then owner Neon check, then merge and push only on the owner's go-ahead. Quit Docker Desktop when done.

## M5 re-review done (2026-10-29, end of session)
- Sonnet scoped re-review ran on a1102ee and 5fff4ae: nothing blocking. Fixed test-first: a critical-to-critical acknowledged test (mutation-checked: dropping the severity guard now fails it) and the `escalate_alert` audit action for non-acknowledged alerts. The "partial points" worry is closed: the database refuses to seal a run without exactly one point per day. Details in docs/SECURITY_LOG.md.
- Verified: gofmt, vet and `go test ./internal/alerts/` pass with the new tests. The full suite was started but stopped when Docker Desktop was quit at the owner's request, so it did NOT finish after these last changes (the last complete green run was on 5fff4ae). Run `go test -count=1 -p 2 ./...` with Docker up before merging.
- Owner decisions open (in TODO.md): ack with expected severity, hysteresis. Still NOT done: Neon check of migrations 00005 to 00007 (the merge gate), merge, push, CI.
- Next action: owner runs the Neon check (M5 plan Task 9 step 6, `read -rs` for the DSN), then says go for merge and push.

## M5 merged and pushed (2026-10-29)
- m5-alerts-charts-demo fast-forwarded into master and pushed to origin (head b1b32d4) at the owner's request, with the Neon check (migrations 00005 to 00007) and a complete full-suite run still NOT done. This push also carries M4. CI on GitHub is the first full-suite run on M4 and M5; result not yet checked.
- Next action: check the `ci` run for b1b32d4 (`gh run list`), then the owner's Neon check.
- CI confirmed 2026-10-29: the `ci` workflow succeeded on GitHub for b1b32d4 (gh run 40945831891) and for the docs commit after it (gh run 40945859372). This is the first CI run covering M4 and M5. Still NOT done: the Neon check of migrations 00005 to 00007.

## M5 Neon check result (owner, 2026-10-30, observed from pasted terminal output of scripts/neon-check.sh)
- First attempt, pooled URL for both queries and migrations: boot failed with "run migrations: apply migrations: FATAL: prepared statement name is already in use (SQLSTATE 08P01)". Cause: the Neon pooler (PgBouncer) with pgx's default prepared statements; earlier pooled boots only passed because no migration had to run. Fixed by `MIGRATE_DATABASE_URL` (b70cd45, local, NOT pushed): migrations use the direct endpoint, queries stay pooled. Config tests added and passing; the change in `cmd/api` has no test of its own, the Neon run is its only check.
- Second attempt (pooled queries, direct migrations): boot 29s, goose applied 00001 to 00007 on a fresh Neon database (the first full run of all migrations there; the 00005 to 00006 upgrade path is still untested), then 15 of 15 checks passed: demo business 201, one critical open low_balance alert, forecast chart ok and experimental with lower, median and upper on every point, ack 200 acknowledged, cash-flow and categories non-empty with shares summing to 10000, empty-business charts empty (forecast no_forecast) and no alerts, unknown business 404.
- Not covered: viewer or stranger roles over real tokens, the rate limits, cold start after suspend, real bank data. The Neon database now holds a demo business and an "Empty Check" business for neoncheck@example.com, plus earlier test businesses.
- Next action: push b70cd45 and 9a9565d (owner's go-ahead), confirm CI, set both URLs on Render, then decide the open alert questions (ack with expected severity, hysteresis).

## Render prep (2026-10-30, local commits, NOT deployed)
- Dockerfile, .dockerignore and render.yaml added. Verified locally: image builds (24 MB) and exits 1 naming the missing variables when run without config. NOT verified: any Render build, Go 1.27 image on Render's builder, cold start time, X-Forwarded-For behaviour (TRUST_PROXY stays false), `APP_ENV=production` behaviour on a live deploy.
- Free tier facts (render.com docs, fetched 2026-10-30): 750 hours a month, spin-down after 15 idle minutes, about 1 minute cold start. The in-process worker sleeps with the service, so syncs and alerts only run while it is awake.
- Next action: owner creates the service from the Blueprint and enters DATABASE_URL (pooled), MIGRATE_DATABASE_URL (direct) and SUPABASE_URL in the dashboard; then check /healthz and a real sign-in.

## First Render deploy (owner, 2026-10-30)
- Owner created the service from the Blueprint (https://sme-cash-flow-api.onrender.com) and it showed Live. Observed by me from this machine with curl: `/healthz` 200 (1.2s), `/readyz` 200 (0.8s, so Neon works from Render), `/api/v1/me` with no token 401 `unauthorized`. Service was already awake, so cold start is NOT measured.
- NOT verified: a real signed-in call against the live URL; Render's X-Forwarded-For behaviour (TRUST_PROXY stays false); whether the first deploy waited for CI; the worker and syncs while the service sleeps; build logs were not seen by me.

## Render live check (owner, 2026-10-30, observed from pasted output of scripts/live-check.sh)
- First run: healthz and readyz 200, but a real token got 401 and so did the demo call. Cause (from the startup log line): Render's SUPABASE_URL was `https://lvuqvtcxnwneuzhcwqjy.supabase.co.` with a trailing dot; the JWKS fetch still worked, but the issuer comparison failed. Owner corrected the variable.
- Second run against https://sme-cash-flow-api.onrender.com: 11 of 11 passed (healthz 0.8s, readyz, /me 200 with a real token, tampered signature 401, no token 401, demo business, alerts list (1), forecast chart ok and experimental, category shares 10000, unknown business 404).
- Hardening: config now refuses a trailing-dot Supabase host (test written first and seen failing). Tests pass; not yet deployed.
- NOT verified: cold start (the service was awake in every run), X-Forwarded-For behaviour (TRUST_PROXY stays false), the worker while the service sleeps, viewer and stranger tokens on the live service.

## Session end (2026-10-30)
- CI confirmed: the `ci` workflow succeeded for f9e20f7 (gh run 41076821987) and for c4c62c0 (41072201529). Live /healthz returned 200 afterwards. NOT confirmed: that Render redeployed f9e20f7 (check the Events tab).
- Next action: measure cold start (idle 15+ minutes, then scripts/live-check.sh); decide the sleeping worker, then the two alert questions; plan M6 (Flutter, Android first). Docker Desktop was started for tests and quit at the end of the session.

## Cold start and alert change (2026-10-31)
- Cold start measured by me with curl from this machine: first `/healthz` after the service had been idle since the day before took 11.9s (200), a repeat 0.64s, `/readyz` 0.75s. The first authenticated call (Neon wake) was not measured.
- Plans written, awaiting review: `docs/superpowers/plans/2026-10-31-m6-flutter-app.md` (Flutter, nothing installed). The worker-on-free-tier question: recommendation is to do nothing yet, because no real provider exists.
- Branch `m5b-alert-ack` (NOT pushed or merged): acknowledge with `expected_severity`, sticky acknowledgement, migration 00008. Verified 2026-10-31 with Docker running: `go test -count=1 -p 2 ./internal/alerts/ ./internal/server/` and the migration backfill test passed; three mutations each failed a test. The full `go vet`, `go build` and `go test -count=1 -p 2 ./...` run also passed (every package ok).
- Reviewer pass ran (Sonnet, read-only, it ran nothing): no blocking findings; leftovers are in TODO.md. Added a raw-body test (null, empty, trailing data, array, 413), which passes. NOT verified: migration 00008 on Neon, a concurrency test of ack against the evaluator, `-race`.
- Next action: owner runs `scripts/neon-check.sh` (it will probably take the idempotent ack path, see TODO.md), then merge on the owner's go-ahead. Other open items: Flutter plan review and the toolchain install. Docker Desktop was quit at session end.

## m5b-alert-ack merged and pushed (2026-10-31)
- Fast-forwarded into master and pushed (head 19f1d75) at the owner's request, before the owner's Neon check. The `ci` workflow succeeded for 19f1d75 (gh run 41217854016).
- Live check afterwards (curl from this machine): `/healthz` 200 in 14.2s (likely a cold start) and `/readyz` 200. NOT confirmed: that Render redeployed 19f1d75 or that migration 00008 ran on Neon (check the Render Events tab and logs). Not run: `scripts/neon-check.sh`, a real-token ack on the live service.

## m5b Neon check result (owner, 2026-10-31, reported as "15 of 15 passed")
- Owner ran `scripts/neon-check.sh` against Neon after the m5b merge and reported 15 of 15 checks passed. I did not see the pasted output, so whether migration 00008 applied (boot log line) and which ack branch ran are NOT confirmed.
- Expected caveat from TODO.md: the demo alert is already acknowledged, so the script probably took the idempotent ack path and did not exercise open to acknowledged or the 409 `severity_changed`.
- Still NOT verified: that Render redeployed 19f1d75 (Events tab), a real-token ack on the live service, concurrency of ack against the evaluator, `-race`.
- Next action: confirm the Render deploy and 00008 in its logs, then M6 prerequisites (owner installs Flutter, approves packages, app id, empty-state action).

## m5b Neon check output seen (owner pasted, 2026-10-31)
- Pasted output of scripts/neon-check.sh: queries POOLED, migrations DIRECT, boot 8s, goose "no migrations to run. current version: 8", 15 passed, 0 failed. Alert was already acknowledged, so the ack step took the idempotent path (open to acknowledged and the 409 are NOT exercised on Neon).
- Inference, not observed: my local run applied nothing, so migration 00008 had already been applied to Neon before it. The only other process that migrates this database is the Render service, so Render most likely ran a build containing 00008 (19f1d75). Confirm in the Render Events tab.

## Session end (2026-10-31, later)
- Flutter 3.47.9 (stable, Dart 3.13.7) cloned to C:\src\flutter and added to the user PATH at the owner's request (observed: `flutter --version`, `flutter doctor`). Nothing is in the repo yet; no `mobile/` folder.
- `flutter doctor`: Flutter OK. Android toolchain NOT ready: Android SDK 36 present, cmdline-tools missing, licenses not accepted. Chrome not found (optional, use web-server). Visual Studio incomplete (not needed). C: had 19.5 GB free afterwards.
- Owner has an Android phone; USB debugging not yet enabled (unverified).
- Neon check output seen: 15 of 15 passed, goose at version 8 (see the section above). Render redeploy of 19f1d75 inferred, not confirmed in the Events tab.
- Next action: owner installs cmdline-tools in Android Studio SDK Manager, runs `flutter doctor --android-licenses`, enables USB debugging, pastes `flutter doctor`. Then answer the M6 owner decisions (package table, app id) and start Task 1. Local commits a673519 and 685a09c are NOT pushed.

## M6 Flutter app, Tasks 1 to 3 (2026-11-02, branch m6-flutter-app, NOT pushed or merged)
- Done and committed: 5c3dd2e scaffold, 2b44906 tokens and theme, e6e34af fonts and Hard widgets, d864ae2 money, dates, API client. Verified 2026-11-02 on this machine: `flutter analyze` no issues, `flutter test` 75 passed. Mutation-checked: 4 of 5 (the fifth, dropping toUtc in parseApiDay, is an equivalent change).
- Owner decisions: packages approved (supabase_flutter, flutter_secure_storage, fl_chart, http, flutter_riverpod), name Solvix, id com.example.solvix, CSV import deferred, design matches the prototype (splash, onboarding, login, dashboard are the reference pages; brand suggestion chip not ported; prototype folder untouched).
- Android toolchain green; the owner's Redmi Note 14 Pro+ is detected by adb and flutter devices (observed). Nothing has been run on it yet.
- NOT verified: fonts and the wght axis on a device; the `mobile` CI job (never run; flutter-action unpinned, no mobile/** path filter); anything against the live API from the app. Plan deviation: ApiClient returns Object? (see CHANGELOG).
- Added scope not yet in the plan: splash, onboarding (copy must be reworded to avoid predict language; three onboard_* images to copy) and login ported from the prototype.
- Next action: owner approves adding supabase_flutter, flutter_secure_storage, flutter_riverpod; verify supabase_flutter default session storage; Task 4 (sign-in and shell). Local docs commits a673519, 685a09c, d51aa03 are also unpushed.

## M6 Flutter app, Task 4 and the intro screens (2026-11-02, later, branch m6-flutter-app, NOT pushed or merged)
- Done and committed (3e1572b to 7afbffd): sign-in and shell with secure session storage, prototype-style sign-in, splash, onboarding. Verified on this machine: `flutter analyze` clean, 148 tests pass. The app ran in Edge (`flutter run -d edge --dart-define-from-file=env.json`), where the owner looked at the splash and onboarding and gave feedback that is now built in.
- Owner decisions: sign in only for now (no create account), biometric button present but disabled as a placeholder, splash waits for a tap, no phone-shaped frame, no brand chip, no pills, Skip is a button, the prototype's orbiting-coin and floating-cube ideas replace the blue frame, onboarding picture 3 replaced.
- NOT verified: anything on the phone. The first Android build (Gradle 9.3.1 distribution) ran at about 35 KB/s on this network, the partial download was about 23 MB when measured, and the build was stopped. No APK exists. Also not verified: real sign-in against Supabase from the app (the owner has not confirmed it), the `flutter_secure_storage` path on Android, bundled fonts on a device, the `mobile` CI job (never run), animation feel (I only measured values in tests, I have not watched it), the tint blend while swiping, equal stage heights across slides with the real font (the test font is wider).
- Not reproduced: the owner saw the splash go straight to login once. Stale preview windows from earlier runs were the likely cause; onboarding tests show the splash tap leads to onboarding on a first run.
- Open: the login still has the prototype's phone-shaped panel (only onboarding was flattened); the splash and onboarding are not yet in the M6 plan document; onboarding copy and card text need owner sign-off; `com.example.solvix` must change before Play.
- Next action: owner decides flatten login or go on to Task 5 (business selection and demo business). For the phone: get Gradle downloaded (faster network or hotspot; the partial file resumes) and run `flutter run --dart-define-from-file=env.json -d <device>` from `mobile/`. `mobile/env.json` is gitignored and holds the owner's Supabase key; never paste it into a file or chat.

## M6 Task 5 done, login flattened, session end (2026-11-02, branch m6-flutter-app, NOT pushed or merged)
- Done and committed: Task 5 (business selection and demo bootstrap) and the flattened login (581a9aa and the Task 5 commit after it). Verified here: `flutter analyze` clean, 186 tests pass, three Task 5 mutations caught.
- Owner direction: essentials first; the UI will be made presentable for users later (the owner was not impressed by the login look and said to come back to it). Do not spend time on visual polish until the owner reopens it.
- NOT verified: anything on the phone (the Gradle download is still the blocker); a real sign-in and a real `GET /businesses` and `POST /demo/business` from the app against the live API (the app was only previewed in Edge and the owner has not confirmed sign-in); `flutter_secure_storage` on Android. Task 5 was tested against a fake API only.
- NOT done before merge: the separate reviewer pass (hostile review and security pass) required by the standing rules; the `mobile` CI job has never run; nothing is pushed.
- Next action: Task 6 (Home: cash position and alert banner), then 7 and 8. Before that, if the owner can: faster network for the Gradle download, then run the app on the Redmi and try a real sign-in with the test user and the demo business. Keep `mobile/env.json` out of chat and git.


## M6 Task 6 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Built test-first: Home with the cash position card (latest balance, 90 day line chart with a spoken summary, empty state with the demo action, error with Retry) and the open-alert banner (server `summary` verbatim, tap switches to the Alerts tab). Added fl_chart (already owner-approved). Verified here: `flutter analyze` clean, 195 tests pass; one mutation (acknowledged alert shown as a banner) was caught.
- NOT verified: anything on the phone (Gradle download still unfinished, about 70 MB of the distribution in the cache; the owner chose to finish the code first and build later); real API calls from the app; the shell wiring (banner tap to Alerts tab) has no test of its own; a failed alerts call hides the banner silently by design; the line chart was only seen in tests, not drawn on a screen.
- Next action: Task 7 (cash flow and categories), Task 8 (forecast), then the phone build and a real sign-in, then the reviewer pass.

## M6 Task 7 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Home now has the cash flow and category sections (see CHANGELOG). `flutter analyze` clean, 205 tests pass, two mutations caught. Owner direction: finish all screens working, then phone test, then rework every page's look.
- NOT verified: phone, live API, the charts drawn on a real screen, the shell tap to the Alerts tab (no test). Gradle download still unfinished.
- Next action: Task 8 (forecast screen), then alerts, transactions and settings screens, then the phone build, then the reviewer pass.

## M6 Task 8 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Forecast screen built and wired into the Forecast tab (see CHANGELOG). `flutter analyze` clean, 215 tests pass, three mutations caught.
- NOT verified: phone, live API, the band chart drawn on a screen, the viewer 403 against a real viewer token, the shell tabs (no shell test for Home banner tap or the Forecast tab). The 403 disable is learned only after a failed attempt, since the app does not know the user's role.
- Next action: alerts, transactions and settings screens, then the phone build and a real sign-in, then the reviewer pass (Sonnet), then the rework of every page.

## M6 alerts screen done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Alerts screen and the three shell tests built (see CHANGELOG). `flutter analyze` clean, 227 tests pass.
- NOT verified: phone, live API, a real viewer token, acknowledge against the real server (409 `severity_changed` reads `error.code` only, not `details.alert`).
- Next action: transactions screen, settings (business switcher, reserve), then the phone build and a real sign-in, the reviewer pass, then the rework.

## M6 transactions screen done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Read-only Transactions tab built (see CHANGELOG). `flutter analyze` clean, 236 tests pass.
- NOT verified: phone, live API (the `amount` field is assumed to be an integer in kobo, from Go source and earlier Neon output), a large list's scroll behaviour (the list is a plain ListView with all loaded rows built).
- Next action: Settings (business switcher, reserve, sign out), then the phone build and a real sign-in, the reviewer pass (Sonnet), then the rework.

## M6 settings done, all tabs built (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Settings tab built (see CHANGELOG); Home, Forecast, Alerts, Transactions and Settings all have screens. `flutter analyze` clean, 266 tests pass.
- NOT verified: anything on the phone (Gradle download unfinished), any call against the live API from the app, owner/admin/viewer tokens, the reserve save against the real server.
- Not built: create account, forgot password, CSV import, account filter, a way to create more businesses, the biometric button.
- Next action (owner order): phone build and a real sign-in with the test user; the reviewer pass (separate Sonnet agent) over the m6-flutter-app branch; then the rework of every page; then push with the owner's go-ahead.

## First live run in Edge (owner, 2026-11-03, observed by me from the run log and the owner's message)
- The app ran in Edge against the live API (API_BASE_URL from env.json) with web security disabled for this test only, in a throwaway browser profile, because the Go API has no CORS support (preflight OPTIONS returned 404 with no Access-Control headers). The owner signed in and reported that "Try the demo business" worked. I did not see the screens; I read only the run log.
- Found and fixed: the unmounted-ref error (see CHANGELOG). Other findings from the owner's walk are not yet reported; the owner will send a video of the pages.
- NOT verified: the Forecast, Alerts, Transactions and Settings tabs against live data, 403 cases, the phone. A browser build still needs CORS on the API (not added; backend change that needs a deploy).

## Owner's prototype video analysed (2026-11-03)
- Owner sent a 2:36 silent screen recording of the AI Studio prototype and asked for the whole design to be implemented. I read 33 frames and wrote docs/design/prototype-video-walkthrough.md (screens, visual language, a table of what the real API can and cannot feed). Colours are sampled from compressed frames, approximate. The video did not show Home, splash, onboarding, login, the pages behind the More rows, or the Trajectory chart.
- Much of the prototype has no backend (Simulate, Sparky AI, digest, push sentinel, invoices, factoring, root causes). Nothing was implemented yet; waiting on the owner's choice on those features and a go-ahead on the plan.

## Prototype parity roadmap drafted (2026-11-03, awaiting owner review)
- Owner chose to build ALL four prototype-only features for real: alert settings and push, Simulate, invoices and receivables, AI (Sparky chat and weekly digest). Draft roadmap: docs/superpowers/plans/2026-11-03-prototype-parity-roadmap.md (M7 design rework on real data, M8 alert settings and push, M9 scheduled items then Simulate, M10 invoices, M11 AI). Nothing built yet.
- Flagged for the owner: push depends on the Render free tier sleeping the worker; push needs a Firebase project and a secret on Render; AI needs an LLM provider chosen after reading its data terms; factoring offers are not built (financial advice); the prototype's "98% Strategic Conviction" and invented root causes will not be shown.
- Next action: owner reviews the roadmap and answers the three M7 questions (Home content, header identity, money labels), then I write the detailed M7 plan.

## M7 started (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Owner answered yes to all three M7 questions (keep Home sections, business name and initial in the header, last week's actual in/out for the tiles) and said go ahead. Detailed plan written: docs/superpowers/plans/2026-11-03-m7-design-rework.md. Task 1 (tokens) done and tested.
- NOT verified: the new colours against the real prototype beyond approximate frame sampling; nothing visual has been built yet.
- Next action: Task 2 (shared soft-style widgets), then Task 3 (shell and tab bar).

## M7 Task 2 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Shared soft-style widgets built and tested (see CHANGELOG). Not seen on a screen yet; they are only exercised in widget tests.
- Next action: Task 3 (shell, yellow pill tab bar with alert badge, header card, floating Top button, Simulate placeholder).

## M7 Task 3 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Shell, tab bar, header card, Top button, Simulate placeholder and a basic More built and tested (see CHANGELOG). 315 tests pass.
- NOT verified: how it looks (never drawn on a screen, only widget tests), a phone, the live API with the new shell. The Edge window you have open still runs the old build.
- Next action: Task 4 (Forecast tab: runway banner, KPI tiles, view bar, horizon card).

## M7 Task 4 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Forecast tab rebuilt: runway banner, KPI tiles, horizon card with day card, markers and scrubber (see CHANGELOG). 340 tests pass.
- NOT verified: how it looks (widget tests only), a phone, the live API, the scrubber's feel with real finger drags, tap-on-chart (not built). The page was only checked at 360 and 400 dp wide.
- Next action: Task 5 (Trajectory/Calendar toggle and the calendar view).

## M7 Task 5 done (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Trajectory/Calendar switch and the calendar built (see CHANGELOG). 370 tests pass.
- NOT verified: how it looks, a phone, the live API, finger accuracy on 40 dp wide tiles.
- Next action: Task 6 (Alerts tab: reserve sentinel card, filter, alert rows and detail sheet).

## M7 Task 6 done, session end (2026-11-03, branch m6-flutter-app, NOT pushed or merged)
- Alerts tab rebuilt (see CHANGELOG). 382 tests pass, `flutter analyze` clean.
- M7 progress: Tasks 1 to 6 done (tokens, soft widgets, shell, Forecast tab, calendar, Alerts). Remaining: Task 7 (More menu), Task 8 (Home tab and polish), Task 9 (verification: Edge run, video comparison, Sonnet reviewer pass).
- NOT verified: anything visual (widget tests only), the phone (Gradle download still unfinished), the new screens against the live API (the Edge window was started before M7 and was closed at session end), a real viewer or admin token. The plan, the walkthrough and the roadmap are in docs/superpowers/plans/ and docs/design/.
- Next action: Task 7 (grouped More menu: business settings, transactions, sign out), then Task 8, then run the app in Edge again (same `--disable-web-security` throwaway profile, needs the owner's approval again) to look at the result with the owner. Nothing is pushed: local commits since the last push include all of M6 and M7.

## M7 Task 7 done (2026-11-04, branch m6-flutter-app, NOT pushed or merged)
- More menu grouped: "Business settings" (opens Settings), Transactions, and a Sign out row in the alert colour. Test-first; `flutter analyze` clean, 383 tests pass. Mutation check of the sign-out row not run.
- NOT verified: how it looks (widget tests only), phone, live API.
- Next action: Task 8 (Home tab and polish), then Task 9 (Edge run with the owner, Sonnet reviewer pass).

## M7 Task 8 part 1 done (2026-11-04, branch m6-flutter-app, NOT pushed or merged)
- Home restyled (soft cards, chip banner), test-first. `flutter analyze` clean, 385 tests pass. No mutation check run.
- NOT done from Task 8: the polish pass (loading, empty and error states in the new style, 375/768/1440 widths, reduced motion, keyboard focus) and the walkthrough re-read. NOT verified: how Home looks, a phone, the live API.
- Next action: the polish pass, then Task 9.

## M7 Task 8 part 2 done, partly (2026-11-04, branch m6-flutter-app, NOT pushed or merged)
- Added: loading spinner label, and width tests for all five tabs at 375, 768, 1440 (no exception thrown; this does not prove it looks right, and 1440 is only stretched). 389 tests pass, analyze clean.
- NOT done: restyling the loading and error views (still plain text and the hard Retry button), a keyboard focus audit, a reduced-motion check beyond what exists, and the walkthrough re-read for missed items. Not seen on a screen.
- Next action: Task 9 (Edge run with the owner, mutation checks, Sonnet reviewer pass).

## M7 Task 8 finished, Task 9 partly (2026-11-04, branch m6-flutter-app, NOT pushed or merged)
- Polish done (see CHANGELOG). 393 tests pass, analyze clean. Mutation checks on runway, badge, shortfall, below-reserve and inflow rules ran; the badge cap survived and got a test.
- Sonnet reviewer pass RAN (read-only, it ran nothing). Findings, none fixed yet: HIGH sign-out leaves cached providers (next user sees the previous user's data), stale forecast shown as current (banner and calendar), banner and calendar can disagree on breach; MEDIUM compact money understates negatives, "Inflow days" is really balance-rise days, "this week" and "All accounts" labels assume the last point is current, two different "lows", alert badge hides a failed alerts call, session expiry leaves a pushed page open, acknowledge catch is narrow and double-sendable, run id shown in the alert sheet; LOW calendar tiles under 48 dp, no Android back handling, weak findsWidgets tests. None verified by me yet.
- Edge run started with the no-CORS flag and throwaway profile; owner has not reported back. NOT verified: how anything looks, the phone, the live API.
- Next action: owner decides which reviewer findings to fix (recommended: sign-out cache, stale wording, negative compact money, Inflow days rename, badge on error, pushed pages on expiry); then push with the owner's go-ahead.

## Video rebuild, steps 1 and 2 partly (2026-11-04, branch m6-flutter-app, NOT pushed or merged)
- Owner was not happy; I re-watched the recording at 2 s sampling and corrected docs/design/prototype-video-walkthrough.md (section 8). The earlier claim that pages behind More were not in the video was wrong.
- Done and committed, tests first: sign-out clears cached data and closes pushed pages; header shows the signed-in email; More rebuilt as "System & Data" with groups and a Back to More page frame; Transactions restyled with direction tiles; Provider connections page with Sync now; Team and permissions page (read only). 411 tests pass, analyze clean. Reviewer fixes done: findings 1 and 9 only.
- NOT done: Sparky pills (no feature behind them), Pre-Shaped Visualizations page, Audit Log (no read route), Invoices, Digest, Executive Profile, Push Sentinel, currency chips; step 3 Forecast tab extras (day card chip, Today/Dip/End pills, calendar dots and legend, day detail card); step 4 Alerts extras; reviewer findings 2, 4, 5, 8. Nothing seen on a screen; Edge window may still be running.

## Video rebuild update (2026-11-04, later; branch m6-flutter-app, NOT pushed or merged)
- Added since the last note: Charts and Provider connections and Team pages under More; forecast arrows, calendar legend, honest labels; reviewer fixes 1, 2, 4, 5, 8, 9 done (see docs/SECURITY_LOG.md). 425 tests pass, analyze clean.
- NOT done: pages with no backend (Invoices, Digest, Executive Profile, Push Sentinel, Audit Log, Simulate content, Sparky); calendar dots and day detail card with scheduled items (needs scheduled items, M9); Alerts Fix With AI and Alert Push buttons (no feature); remaining review findings listed in the security log. Nothing seen on a screen yet; Edge window may still be running (stop it, delete the solvix-edge-profile folder).

## Home and More rebuilt from the new videos (2026-11-05, branch m6-flutter-app, NOT pushed or merged)
- Done and committed (dff85ac, 834cbb0, a7c34f0, 41cfd48): Home, the More list and its pages and sheets, the header card, Executive Profile, Team page, Charts tabs. 456 tests pass, analyze clean. The owner confirmed the header and Executive Profile now match what they wanted. NOT verified: phone, the live API beyond the owner's Edge look, the reviewer pass (not run on any of today's code).
- Owner decisions today: follow the videos back to back; buttons and fields the video shows but the app cannot back are shown and say they are not in the app yet (no fake data). The Sparky AI name will change later (the pill is a placeholder).
- Still Coming soon: Audit Log (no read route), Invoices and Receivables (M10), Weekly Executive Digest (M11), Push Sentinel settings (M8). The owner rejected the first M8 plan; no M8 work started.
- Not yet matched to a video: Provider Connections, Business Settings, Transactions, Audit Log, Invoices pages. Next action: the owner picks the next section to rebuild.
- Edge testing: run `flutter run -d edge --web-port 5555 --dart-define-from-file=env.json` with the no-CORS flag and a throwaway profile; stop the dartvm process on port 5555 and close the Edge windows using solvix-edge-profile before relaunching. Stop it and delete the profile folder when done.

## Forecast tab and calendar history (2026-11-05, branch m6-flutter-app, NOT pushed or merged)
- Done: Forecast tab matched to the prototype video (df119ea) and the calendar month browser with the server change for any date range (21b2144 and the Flutter commit after it). 473 Flutter tests pass, analyze clean, Go charts tests pass (go build and go vet clean for the whole module). Mutation checks ran on the server span cap and the not after yesterday rule.
- NOT verified: the new server route on Neon or Render (not deployed; the live app shows the forecast days and a "Past balances could not be loaded" note until the branch is merged and pushed), the query plan with years of data, a phone, the reviewer pass on any of today's code.
- Decision pending: how to test live (push master and let Render deploy after CI, or run the API locally against Neon). Gmail tracking: nothing exists in the repo; it needs its own plan before code.
- Next action: owner decides how to test the new route; then reviewer pass and push with the owner's go-ahead.

