# TODO

## Open
- [ ] Owner reviews the slice roadmap (docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md)
- [x] Owner signed off the M1 member-change invariants and admin power (2026-10-09)
- [x] Owner ran the real Supabase token check (2026-10-09)
- [ ] Decide iOS path (Mac or cloud build, Apple developer fee) before M6
- [ ] Owner creates a free Supabase project (needed for M1) and a Mono account (needed for M3)
- [ ] Decide Flutter version (Go 1.27.0 installed, M0 skeleton built on branch m0-skeleton)
- [ ] Build the backtest harness and seeded Nigerian SME demo data
- [ ] Ask Mono directly whether a forecasting app qualifies for live access

- [ ] Pick the Phase 2 chatbot LLM provider after reading its data terms

## From the M0 final review (carry into M1)
- [ ] Neon cold start: bounded retry with backoff at boot and set MaxConnIdleTime below the suspend window (boot and migrate verified on Neon 2026-10-09; cold start after suspend still untested)
- [x] /readyz caches the DB ping for 3s (done in the M1 fix wave); still point Render health checks at /healthz
- [ ] Recover: a nil logger panics in the recover path; log a truncated panic value plus stack; skip the envelope if headers were already written; add a test through server.New that a panic route returns a request_id
- [ ] 405 uses code bad_request: add method_not_allowed to the spec or note it; HEAD /healthz returns 405 (uptime pingers use HEAD)
- [ ] Shutdown: call stop() right after ctx.Done so a second SIGTERM works; a Shutdown timeout is reported as a misleading fatal
- [ ] Validate Port (1-65535) in config.Load and reject sslmode=disable when APP_ENV=production (SUPABASE_URL https check is done)
- [ ] Tests: unreachable-host db test, a main/run test for the missing DATABASE_URL exit, a stronger envelope-shape leak assertion in server_test.go
- [ ] CI: SHA-pin actions, add concurrency and timeout-minutes; CI has never run on GitHub

## From the M1 Task 1 review
- [ ] Split DB roles: least-privilege runtime role (GRANT SELECT, INSERT on audit_events, no ownership, REVOKE UPDATE, DELETE, TRUNCATE) and a separate migration owner role; see docs/SECURITY_LOG.md
- [ ] Consider ALTER TABLE audit_events ENABLE ALWAYS TRIGGER so triggers survive session_replication_role=replica
- [ ] Add a test that the runtime role cannot DROP TRIGGER or DISABLE TRIGGER on audit_events

## From the M1 Task 9 review
- [ ] Verify Render's X-Forwarded-For behaviour (is the real client address the last entry, can the service be reached directly?)
- [ ] Set TRUST_PROXY=true in the Render environment only after that check; until then one global failed-auth bucket of 60/min is shared
- [ ] Revisit the ChargeOnDeny cost (verify CPU during a bad-token flood) if CPU becomes an issue; see docs/SECURITY_LOG.md
- [ ] Verify in the keyfunc/jwkset source that JWKS refresh is rate limited (assumed in the security log, not checked)
- [ ] Plan an edge or WAF per-IP limit (and Redis when scaled out): in-memory limiting is bypassable by an attacker with a large address space

## From M1 Task 10 and the final review
- [x] JWKS verifier keeps serving cached keys after a failed refresh (test added 2026-10-09)
- [ ] Add a Go test that a signature whose last base64url character differs still verifies (documents the encoding behaviour)

Features:
- [ ] Invite member by email (needs the Supabase admin API; today members are added by user_id)
- [ ] Idempotency key for business creation
- [ ] Decide per-IP limit scope (failed-auth only today)
- [x] Business create and list ran through the Neon pooled endpoint on 2026-10-13 (201 and list OK; `-pooler` in the host confirmed afterwards)
- [ ] Neon cold start after suspend (idle about 5 minutes, then a request)

Hardening and data:
- [ ] Business cap per user, and LIMIT 100 plus pagination on ListForUser
- [ ] Denied-audit amplification: a member can write unlimited denied rows (throttle or aggregate)
- [ ] Down migration drops audit_events (dev only; comment it or remove it)
- [ ] Advisory lock around Migrate (goose SetBaseFS and SetDialect are globals; two instances booting together)
- [ ] Reject unicode line separators, zero-width and bidi characters in business names (IsControl misses U+2028, U+2029)
- [ ] Typed-nil Before/After in audit is stored as jsonb null, not SQL NULL (callers must pass sanitised DTOs)
- [ ] Business row is locked before authz, so a stranger who knows a UUID can briefly serialise writes
- [ ] Runtime DB role split (see the Task 1 section above); until then the API role can bypass the audit triggers

HTTP behaviour (decide, then document):
- [ ] Add WWW-Authenticate: Bearer to 401 responses
- [ ] Lowercase "bearer" is rejected on purpose (strict, fail closed); revisit if a client breaks
- [ ] 405 code and HEAD /healthz (see the M0 item above; not repeated)
- [ ] Token revocation: stateless verification keeps banned users valid until exp (about 1 hour)
- [ ] Boot time: 60s migrate timeout plus JWKS fetch; check Render's boot deadline

Test weaknesses to fix:
- [ ] Authz e2e test uses GET for every path instead of each route's method and body
- [ ] Stranger test does not compare real, fake and bad-id response bodies for equality
- [ ] Race test should assert exactly one 204 (proves the race actually fired)
- [ ] Denied-row query should also check the action column
- [ ] Concurrent-loser ErrForbidden has no deterministic test; route-gating mutation test is fragile on a zero-value T
- [ ] Authz matrix: package-level role slices are mutable; TestDefaultDeny lacks an empty action and unknown role over all actions

## From M2 (ledger and CSV import)
- [ ] Real bank CSV samples (GTBank, Access, Zenith, Moniepoint, OPay) to check header aliases, fixtures and categorizer keywords; all current ones are synthetic guesses
- [ ] Pending versus posted: no status column rule yet
- [ ] Footer rows such as "Total" or "Closing balance" are rejected today
- [ ] Account rename and soft delete endpoints
- [ ] Import history listing (GET /imports)
- [ ] Weight the per-user rate limit by upload bytes
- [ ] Narration edited by the bank later imports as a new row (no fuzzy dedupe); document or handle
- [ ] Any future CSV export must neutralise formula cells (prefix =, +, -, @, tab, CR with a single quote)
- [ ] Optional Supabase Storage retention of uploaded files (only SHA-256, size and counts are kept now)
- [ ] Verify Render's read timeouts allow a 5 MiB upload (handler extends its own read deadline to 90s; untested)
- [ ] Add a test for the 90s import read-deadline override

- [x] Cap businesses per user: 10 live businesses created per user (2026-10-14)
- [ ] Add a test that discriminates the write-deadline reset after the body is read
- [ ] F1 value check only knows D, C, DR, CR, DEBIT, CREDIT; confirm against real bank exports
- [ ] Multi-instance: the one-import-per-business and upload guards are in process memory; the hourly and row caps can overshoot across instances (use an advisory lock or a table counter)
- [ ] Audit row for import attempts refused by the row cap (today the refusal is an import row with no inserted rows and no audit event)

- [ ] Decide the 500,000 per-user row ceiling (my default) and document the business and row caps for API clients
- [ ] Upload permit is held up to 90s after a dropped upload; 25s deadline also covers commit; audit row for refused over-cap imports
- [ ] Reject or flag numeric 1/0 direction flags; "Opening balance for <text>" still imports
- [ ] Re-review the 2026-10-22 fixes with an agent; mutation-check the per-user ceiling test
- [ ] M3: jobs queue, fake provider and webhook are built on m3-jobs-sync (review fixes 65687cc); still open: re-review, mutation checks, -race, merge decision, Mono adapter once an account exists

## Deferred
- [ ] Redis (cache, rate limits) when more than one API instance runs
- [ ] TimescaleDB when time-series volume justifies it
- [ ] Python/FastAPI ML service when the model outgrows a Go baseline
- [ ] Full observability stack (OpenTelemetry, Prometheus, Grafana, Loki)
- [ ] Additional providers (Plaid, Yodlee, QuickBooks, Xero)
- [ ] Separate worker deployment (needs paid hosting)
- [ ] Legal review of CBN open banking and NDPA obligations before selling

- [ ] Intermittent test failures when all packages run in parallel on Windows: internal/audit failed once (rootless Docker not supported, daemon busy) and internal/server failed once on a full `go test ./...` (failing test not captured); both passed on an immediate re-run (2026-10-09). Investigate: run with `-p 1` or limit container concurrency, and capture the failing test name next time.

- [ ] Flaky: internal/server TestUserLimitKeysOnVerifiedUserNotIP fails intermittently (1 of 15 isolated runs, and once in a full run on 2026-10-14). It sends 605 requests and allows only 5 tokens of refill margin (0.5s at 10 tokens/s), so a slow loop refills past it. Not confirmed on master. Fix by widening the margin or using a limiter with an injectable clock.

## From the M3 second review (gates for the Mono adapter)
- [ ] GATE: bind `external_ref` to the caller through the provider's link or OAuth flow; free text is only acceptable for the mock
- [ ] GATE: settle cursor and window semantics once the real provider's ordering is known; add a cursor reset path
- [ ] Quarantine table and a user-facing count for rows the sync skips
- [ ] Per-connection delivery bucket, replay dedupe on webhook timestamp and signature, and a retention sweep for done and dead jobs
- [ ] Make `Queue.Fail` store a fixed class by default instead of `cause.Error()`
- [ ] Stable sort and explicit page dedupe in InsertProviderRows; decide what a provider correction does
- [ ] Mutation-check the worker, webhook cap and revive tests; run `-race`

## From M4 (forecast)
- [x] Migration 00005 and internal/forecastrun (store and read a run), 2026-10-22
- [ ] Cap runs per business (today distinct inputs each add a run; the route needs a rate limit) and check migration 00005 on Neon
- [ ] Apply known scheduled items (payroll, rent) explicitly instead of leaving them in the residuals
- [ ] Calibrate the band (coverage is 62 to 70 percent at mid horizons, 98 percent at day 30 on the steady seed)
- [ ] Forecast route and the run_forecast job (M5 depends on this)
- [ ] Reviewer pass on internal/forecast; mutation-check the tests

## From the M4 review (fix before the forecast route, in this order)
- [x] Make net_kobo and the balance band consistent (one definition); centre and weekday-stratify the residuals (b923804)
- [x] (ef9615a) Backtest: add predict-zero and trailing-mean benchmarks; drop WAPE on net flow; n/a for zero denominators; handle the discarded hasBand error
- [x] (b8a2431) Seal runs: block INSERT into forecast_points after creation (count must equal horizon_days); test session_replication_role and owner bypass
- [x] (cae8ccc) Latest: take a horizon or order by as_of; expose staleness
- [x] (1478b6c) Insufficient history by count of non-empty days and recency, not by span
- [x] Model parameters in the idempotency key; balance and history read in one statement (one snapshot, no full-ledger scan); per-business run cap of 500 (my default); purge_forecasts(business) for a soft-deleted business (owner chose option A, 2026-10-26)
- [x] (2026-10-26, owner chose all of my recommendations) Run-cap lockout: Run accepts only horizons 7, 14, 30 and 90 (AllowedHorizons), so at most 4 runs a day per business; cap stays 500; add a rate limit with the route. Was: DECISION NEEDED (re-review MEDIUM 1): the 500-run cap is a permanent lockout. Runs are immutable and key on input hash, so every day, every ledger edit and every horizon (1 to 90) adds one; a writer can reach 500 in about 6 days. Options: restrict horizons to a short fixed list; cap per (business, horizon) with retention that compacts old runs (needs the immutability rule relaxed); or raise the cap and rate limit the route
- [ ] Re-review LOW items: REVOKE UPDATE on businesses.deleted_at from the app role or make purge_forecasts SECURITY DEFINER (the purge setting is a plain GUC); collapse ErrNotFound and ErrNoMembership; cmd/backtest finds the baseline by index; hasBand is set from the last origin
- [ ] Wire purge_forecasts into a real erasure job. It is NOT called from business.Delete: soft delete keeps transactions too, and erasure of production data needs the owner's say-so
- [x] Rate limit the run_forecast route (10 a minute per user, built 2026-10-26)
- [x] (built 2026-10-26) HTTP layer must map both ErrNotFound and authz.ErrNoMembership from forecastrun to the same 404 (review finding 9)
- [ ] Review finding 10 leftovers: unchecked int64 sums in Go, percentile 50 takes the lower middle, "as of yesterday UTC" is a day behind in Lagos 00:00 to 01:00, overlapping backtest origins
- [ ] Decide the model: baseline does not beat predict-zero on seeded data (docs/forecast-backtest.md)
- [ ] Better tests: Hash over dates, length and opening balance; concurrent Run; 365-day cap vs balance; Latest across businesses
- [x] (2026-10-26, owner approved "prune, merge after") Run retention, built: runs older than 30 days that a newer run supersedes (same business and horizon) are prunable, enforced in the delete trigger; Run calls prune_forecasts before the cap check; new per-business limit of 16 new runs in 24 hours (409 cap stays as a backstop, the daily limit answers 429). 30 days and 16 are my numbers (owner's default of 90 days could not bound storage under the cap: 16 * 90 > 500). Reviewer pass pending
- [ ] Not tested at the route: the daily limit over HTTP (429), 409 over HTTP, oversized body (413), role changing mid-request
- [x] (2026-10-27) Retention review fixes: migration 00006 (indexes, set-based prune, retention moved out of 00005), Retry-After on the daily-limit 429, advisory lock before the insert
- [ ] Before merging m4-forecast: confirm 00005 and 00006 on Neon (upgrade path from an already-migrated 00005 is untested), then merge with the owner's go-ahead
- [ ] Prune writes no audit event; consider logging the removed count
- [ ] Daily run limit is per business, so one writer can use all 16 runs a day; decide whether it should also be per user
- [ ] Pin the isolation level the run limits rely on (READ COMMITTED) with a test
- [ ] Measure prune cost on a large forecast_points table (the new indexes are not benchmarked)
- [ ] Run returns an older run when the ledger returns to a past state (documented, not changed)
- [ ] (re-review 2026-10-27, low) Run now takes the per-business advisory lock on every call, including no-op re-runs, and waits with no lock_timeout while holding a pooled connection (pool is 10): add SET LOCAL lock_timeout or pg_try_advisory_xact_lock with a 429 or 503
- [ ] (re-review, low) The 16 * 30 + 4 < 500 test only compares constants; add a test that exercises the 30 day rule in SQL against the cap. Add a waitForSlot test with a lowered dailyRuns (OFFSET above 0)
- [ ] (re-review, info) A forged app.forecast_prune setting can delete only the points of a prunable run, leaving fewer than horizon_days points (never the latest run of a horizon); needs raw SQL access
- [x] Owner reviews docs/superpowers/plans/2026-10-27-m5-alerts-charts-demo.md and answers its five owner decisions (done; M5 built on m5-alerts-charts-demo)
- [ ] Push master to origin and confirm CI for the M4 commits (not pushed yet)

## From the M5 task reviews
- [ ] Task 1: business.Update validates input before the role check, so an unauthorized empty or out-of-range reserve gets 400/422 with no denied audit row; revisit in the final review
- [ ] Task 1: extra index alerts_business_created_idx kept for the alert listing query
- [ ] Task 2: hook.go declares an unused OnCreate type (WithOnCreate takes a raw func type); use it or delete it
- [ ] Task 2: TestNon30DayRunIsIgnored never evaluates the 7-day run, so the horizon filter is not covered by its closing check
- [ ] Task 2: a refresh_alert audit row is written on every repeat evaluation of the same run (retried jobs only); revisit if audit volume matters
- [ ] Task 3: ErrTooManyRuns completion has no test; a business at the 500-run cap gets no post-sync forecast or alert evaluation (known cap behaviour)
- [ ] Task 3: the chain has no test for a soft-deleted connection or a failed enqueue; forecast_pipeline_test seeds rows from the wall clock (midnight rollover); run_forecast handler lacks the uuid.Nil check the evaluate handler has
- [ ] Task 4: no concurrent double-acknowledge test (logic sound via FOR UPDATE); List has no in-tx role re-check (consistent with ledger reads, unlike forecastrun Latest); uuid.Parse accepts urn:uuid and braced forms (harmless)
- [ ] Task 5: cashflow.go date_trunc($3, date) resolves to the timestamptz overload so week and month boundaries depend on the session TimeZone (cast to timestamp); overflow-to-500 path untested; no test for a transaction exactly on the window-start day; rate-limit test relies on 20 requests inside about 1s; no test pins limiter-before-authz order; guarded router built twice in handlers.go; import order
- [ ] Task 6: a real category named "other" is indistinguishable from the rollup row (add an is_other flag); a soft-deleted business or removed membership mid-request gives a 500 not a 404 in the forecast chart (narrow race, judged acceptable); band-order test only checks fixture order; no test for a remainder tie involving "other" or 1e13-scale totals
- [ ] Task 7: CoverageBPS is 0 for models with no band (client could misread; consider omitting or asserting the has_band pairing); NaN maps silently to 0 kobo in roundKobo; no per-business coalescing of backtests (123 ms each, behind the shared limiter); implementation and tests were written in one pass (no separate RED run)
- [ ] Task 8: demo test pins only "exactly one open low_balance alert", not severity or first-breach day; the demo alert opens critical on forecast day 1 (reserve 11.5M vs 1.2M opening), a product choice for the owner; business inserted with is_demo=false then updated (could be one statement); finishIfMissing runs a synchronous forecast on a repeat call when no run exists (bounded by the 3 a minute limiter); import order

## From M5 (alerts, charts, demo)
- [x] (2026-10-30) Migrations 00001 to 00007 and the M5 owner walk ran on Neon, 15 of 15 passed (direct migrations URL, pooled queries)
- [x] Master pushed and CI green for M5 (2026-10-29)

## From the M5 alerts re-review (2026-10-29)
- [x] (2026-10-31, branch m5b-alert-ack, not merged) Acknowledge carries `expected_severity` and returns 409 `severity_changed`; reopen only above the acknowledged severity (plan: docs/superpowers/plans/2026-10-31-alert-ack-severity-and-sticky-ack.md)
- [x] m5b-alert-ack: reviewer pass done, merged and pushed (19f1d75), owner Neon check 15 of 15 reported 2026-10-31 (00008 line in boot log not seen by me)
- [ ] m5b reviewer (Sonnet, 2026-10-31, read-only, ran nothing): no blocking findings. Open: concurrency test for ack against EvaluateRun (hold the business lock in one tx, ack in another); `scripts/neon-check.sh` will likely hit the idempotent branch on Neon because the demo alert is already acknowledged (the backfill makes it so), so it does not exercise open to acknowledged or the 409; the script also depends on list order for `.[0]`; ack with an empty body or `{}` is now a 400 (breaking, no other known caller)
- [ ] Resolve-boundary flapping (balance bouncing across the reserve opens a fresh alert each time) left out on purpose; revisit with real data
- [ ] Concurrency tests: evaluator versus ack, evaluator versus evaluator, and the FOR NO KEY UPDATE lock

## From the Neon check (2026-10-30)
- [ ] Push b70cd45 and 9a9565d to origin and confirm CI
- [x] (2026-10-30, Live, healthz/readyz 200) Create the Render service from render.yaml and set DATABASE_URL (pooled), MIGRATE_DATABASE_URL (direct), SUPABASE_URL in the dashboard (files built 2026-10-30, not deployed)
- [ ] Decide how to keep the in-process worker awake on the free tier (external pinger or paid plan)
- [ ] Test the 00005 to 00006 upgrade path (the Neon database was migrated fresh)
- [x] (2026-10-30) `run` migrates on MIGRATE_DATABASE_URL: test in cmd/api/main_test.go, mutation-checked
- [ ] Check pooled queries beyond the walk (rate limits, viewer and stranger tokens); (done) a `-pooler` host in MIGRATE_DATABASE_URL is refused at boot
- [ ] Clean up Neon test data: demo, "Empty Check", "Pooled Check", two "CSV Check" businesses
- [ ] Measure Render cold start (no traffic for 15+ minutes, then run scripts/live-check.sh)
- [ ] Verify Render's X-Forwarded-For behaviour before setting TRUST_PROXY=true
- [ ] Boot-time cross-check that the verifier's issuer matches a token-free source (for example the JWKS or discovery document), so a wrong SUPABASE_URL fails at boot instead of rejecting every user

## M6 setup (2026-10-31)
- [x] Flutter SDK installed at C:\src\flutter (3.47.9)
- [ ] Owner: Android cmdline-tools, `flutter doctor --android-licenses`, USB debugging on the phone, paste `flutter doctor`
- [ ] Owner decisions: package table, Android app id and name, empty-state action, Task 2 token proposal
- [ ] Confirm in the Render Events tab that 19f1d75 deployed
- [ ] Push local docs commits (a673519, 685a09c) with the owner's go-ahead

## M6 progress (2026-11-02)
- [x] Tasks 1 to 3 (scaffold, tokens and theme, fonts and Hard widgets, money, dates, API client) on m6-flutter-app
- [x] Owner decisions: packages, name Solvix, id com.example.solvix, CSV import deferred, prototype look
- [ ] Add splash, onboarding and login tasks to the M6 plan; reword onboarding copy; copy the three onboard_* images
- [ ] Task 4 onward (needs supabase_flutter, flutter_secure_storage, flutter_riverpod approval and a check of where supabase_flutter stores sessions)
- [ ] mobile CI job: pin flutter-action to a SHA, add a mobile/** path filter, push the branch to see it run
- [ ] Check how the bundled fonts and the wght axis render on the phone
- [ ] Change application id from com.example.solvix before any Play release
- [ ] Push m6-flutter-app and the local docs commits with the owner's go-ahead

## M6 progress (2026-11-02, later)
- [x] Task 4 (sign-in and shell), splash, onboarding, sign-in look on m6-flutter-app
- [ ] Owner: faster network or hotspot so Gradle finishes, then run the app on the Redmi and check fonts, secure session storage and a real sign-in
- [ ] Owner: confirm sign-in works from the app (or send the error text); watch the splash and onboarding on the phone
- [ ] Flatten the login's phone-shaped panel to match onboarding (owner has not decided)
- [ ] Task 5 (business selection and demo business), then Tasks 6 to 8 per docs/superpowers/plans/2026-10-31-m6-flutter-app.md
- [ ] Add splash, onboarding and login tasks to the M6 plan document
- [ ] Owner sign-off on the onboarding copy and the splash card text
- [ ] Mutation-check the splash coin no-squeeze test and the animation timing tests
- [ ] Pin the mobile CI flutter-action to a SHA, add a mobile/** path filter, push the branch to see CI run
- [ ] Push m6-flutter-app and the local docs commits with the owner's go-ahead

## M6 after Task 5 (2026-11-02)
- [x] Task 5 business selection and demo bootstrap; login flattened
- [ ] Task 6 Home part 1 (cash position and alert banner), Task 7 Home part 2, Task 8 forecast screen, then alerts, transactions, settings
- [ ] UI polish pass for users (deferred by the owner: onboarding, login and splash look), after the essentials work on a phone
- [ ] Real-API check from the app: sign in, list businesses, create the demo business (needs the phone build or the Edge preview with the owner's test user)
- [ ] Reviewer pass (separate agent, Sonnet not Opus) over the m6-flutter-app branch before any merge
- [ ] Settings screen: a way to switch business (selection exists in memory only, no picker yet)

## M6 after Task 6 (2026-11-03)
- [x] Task 6 Home part 1 (cash position and alert banner)
- [ ] Test the shell wiring: banner tap switches to the Alerts tab
- [ ] Tasks 7 and 8, then the phone build (finish the Gradle download) and a real sign-in
- [x] Task 7 Home part 2 (cash flow and categories), 2026-11-03
- [x] Task 8 forecast screen, 2026-11-03
- [ ] Alerts screen (list, acknowledge with expected_severity), transactions screen, settings (switch business, reserve), then phone build
- [ ] Shell tests: Home banner tap opens Alerts, Forecast tab shows the forecast
- [x] Alerts screen and shell tests, 2026-11-03
- [ ] Transactions screen, settings (business switcher, reserve)
- [x] Transactions screen (read only), 2026-11-03
- [ ] Settings screen: business switcher, operating reserve (owner/admin only), sign out
- [ ] Transactions: lazy list for long histories; filter by account
- [x] Settings screen (business switcher, reserve, sign out), 2026-11-03; all five tabs built
- [ ] Phone build and a real sign-in; reviewer pass (Sonnet) over m6-flutter-app; rework of every page; push
- [ ] Tabs rebuild and refetch on every switch; decide whether to keep their state
- [ ] Settings: add a business, rename a business
- [x] Fix: ref used after unmount when leaving a screen during a save (5 sites), 2026-11-03
- [ ] Owner video of the pages: review against the prototype and note rework items
- [ ] CORS on the Go API only if a browser build is wanted (allow-list, deploy; needs the owner's go-ahead)
- [x] Owner decision (2026-11-03): build all four prototype-only features for real (see the parity roadmap); factoring excluded pending your say
- [ ] Owner reviews docs/superpowers/plans/2026-11-03-prototype-parity-roadmap.md and answers the three M7 questions
- [ ] Plan and build the design rework from docs/design/prototype-video-walkthrough.md (nav, header card, KPI tiles, forecast horizon card, calendar matrix, alerts sentinel and detail sheet, More menu)
- [x] M7 Task 1 tokens
- [ ] M7 Tasks 2 to 9 (docs/superpowers/plans/2026-11-03-m7-design-rework.md)
- [x] M7 Task 2 shared soft-style widgets
- [x] M7 Task 3 shell, tab bar, header card, Top button
- [x] M7 Task 4 Forecast tab (banner, KPI tiles, horizon card)
- [ ] Forecast: tap the chart to pick a day (not built)
- [x] M7 Task 5 calendar view
- [ ] Check calendar tile width on a real phone (about 40 dp at 360 dp wide)
- [x] M7 Task 6 Alerts tab
- [ ] M7 Task 7 More menu, Task 8 Home and polish, Task 9 verification
- [ ] Push m6-flutter-app (all of M6 and M7 so far is local) with the owner's go-ahead
- [x] M7 Task 7 More menu (2026-11-04)
- [x] M7 Task 8 part 1 Home restyle (2026-11-04)
- [ ] M7 Task 8 part 2: polish pass (states, 375/768/1440, reduced motion, focus) and walkthrough re-read
- [x] M7 Task 8 part 2 (partial): spinner label, width tests
- [ ] Restyle loading and error views, keyboard focus audit, reduced motion check, walkthrough re-read
- [x] M7 Task 8 polish: reduced motion for charts, splash keys, error view (2026-11-04)
- [ ] M7 reviewer findings (Sonnet, 2026-11-04): fix HIGH 1 to 3 and MEDIUM 4 to 9 test-first, log in docs/SECURITY_LOG.md; LOW: calendar tile size, Android back (PopScope), audit findsWidgets tests, onboarding dots keyboard access
- [ ] Business Settings row subtitle should show the reserve; stop the Edge process and delete the solvix-edge-profile folder when the owner is done
- [x] Home, More, header card, Executive Profile, Team page and Charts tabs rebuilt from the 2026-11-05 videos (456 tests, committed)
- [ ] Owner picks the next section to match to the videos (Provider Connections, Business Settings, Transactions, Audit Log, Invoices pages are not yet matched)
- [ ] Reviewer pass (Sonnet, separate agent) over today's Home and More code before any merge
- [ ] Rename the Sparky AI pill when the owner chooses the new name
- [ ] Stop the Edge run and delete the solvix-edge-profile folder when the owner is done
- [x] Forecast tab matched to the video; calendar month browser; cash-position from/to and first_day (2026-11-05)
- [ ] Decide how to test the new cash-position range live (merge and push for a Render deploy, or run the API locally against Neon) and check the query plan with a few years of data
- [ ] Calendar: scheduled-item dots and the Scheduled Payroll chip wait for M9 (scheduled items)
- [ ] Plan Gmail transaction tracking before any code (Google sign-in permission, parsing, stored data, deletion, what the user sees); touches auth and personal data

