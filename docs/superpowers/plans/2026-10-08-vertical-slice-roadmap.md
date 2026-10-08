# Vertical Slice Roadmap

> **For agentic workers:** This is a roadmap, not a task list. Each milestone gets its own detailed bite-sized plan (written when the previous milestone is accepted) and is executed with superpowers:subagent-driven-development or superpowers:executing-plans. Steps in those plans use checkbox (`- [ ]`) syntax.

**Goal:** Ship the smallest end-to-end product that proves the idea: a Nigerian SME owner sees their cash position, a categorized money in/out history, and a 30-day forecast with an honest uncertainty range and a low-balance alert, working on seeded demo data and Mono sandbox data.

**Architecture:** Go modular monolith (API, with the job worker loop in the same process) on Neon Postgres, Supabase Auth for identity, a baseline forecast in Go validated by a backtest harness, and a Flutter app that renders pre-shaped API data. Reduced free-tier stack from `docs/MASTER_ARCHITECTURE.md` section 14.1.

**Tech Stack:** Go, Neon PostgreSQL, Supabase Auth, Flutter (Android first) with `fl_chart`, Docker (test database only), GitHub Actions, Render free web service, Sentry free tier.

**Spec:** `docs/MASTER_ARCHITECTURE.md` (sections 5, 8, 9, 10, 11, 14.1, 19). UI reference: the AI Studio prototype at `C:\Users\uwakw\Documents\sme-cash-flow-predictor (1)` (screens and flows only; its data layer and forecast engine are discarded).

## Global Constraints

- Free tiers only. No paid service until there is a paying user.
- Money is integer kobo plus currency code `NGN`. No floats anywhere in money paths. One currency per business.
- All ids are UUIDs.
- Default deny authorization, enforced in Go (`internal/authz/matrix.go`). The mobile app never decides.
- Every route declares its action. A business the caller has no membership in returns 404, a missing role permission returns 403.
- Every state-changing request writes an append-only audit event, allowed or denied.
- No secrets in the repo or the app. `.env` is never committed.
- Server errors never return stack traces, SQL, or internal paths.
- An LLM never produces a forecast number. Phase 2 chat is out of this slice.
- A forecast line is never drawn without its uncertainty band.
- Every provider payload is idempotent: duplicate webhooks or re-syncs create no duplicate transactions.
- Type-clean and tests green before every commit. Conventional commit format.
- Anything touching auth, permissions, or production data is flagged to the owner before it is changed.

## Review Focus

The inputs and conditions most likely to bite a real user, each pinned to a milestone's tests:

1. **A business with fewer than 8 weeks of history (M4).** The forecast must say "not enough history" and show a wide range or refuse, never a confident line.
2. **Re-importing the same CSV or replaying a Mono webhook (M2, M3).** No duplicate transactions, same final balance.
3. **A CSV with Nigerian formats (M2).** Amounts like `1,250,000.50`, `₦` prefixes, DD/MM/YYYY dates, debit and credit columns, and messy narrations must parse or be rejected with a row-level error, never silently misread.
4. **A user with no membership, or the wrong role, hitting another business's id (M1).** 404 for strangers, 403 for insufficient role, and no data leaked in either response.
5. **A worker that dies mid-job (M3).** The lease expires and the job is retried exactly once more, not lost and not run twice.
6. **Cold start on the free host (M7).** The first request after sleep takes about a minute; the app shows a loading state and retries, not an error.
7. **An empty business (M5, M6).** Zero transactions renders an empty state with a call to action, not a crash or a flat zero chart.

## File Structure (target)

```text
cmd/api/main.go                 process entry: HTTP server + in-process job worker
internal/config/                env loading and validation
internal/db/                    pgx pool, migrations runner
internal/authn/                 Supabase JWT verification (JWKS)
internal/authz/                 role-action matrix and middleware
internal/audit/                 append-only audit writer
internal/business/              businesses, memberships
internal/ledger/                accounts, transactions, dedup, categories
internal/ingest/csv/            CSV parsing and import
internal/provider/              provider interface + mono sandbox adapter
internal/jobs/                  queue, leases, reaper, worker loop
internal/forecast/              Forecaster interface, baseline, naive, backtest
internal/charts/                pre-shaped chart series
internal/demo/                  deterministic seeded Nigerian SME data
migrations/                     SQL migrations
mobile/                         Flutter app
docs/                           architecture, plans, security log
```

## Milestones

### M0: Tooling and skeleton

**Deliverable:** `go run ./cmd/api` serves `/healthz`, CI runs tests, Docker test DB works.

- Install Go (owner approval first; prefer `winget`). Flutter is installed in M6 instead, so its large Android SDK download happens only when needed.
- Initialise the Go module, `cmd/api`, config loader with required-env validation.
- Add dependencies, each pinned after checking the current stable version: `pgx` (Postgres driver), `chi` (router), `golang-jwt` plus a JWKS fetcher (Supabase JWT verification), `goose` (migrations), `testcontainers-go` (throwaway Postgres in tests), `sentry-go`. All are small, widely used libraries; none is installed without the owner seeing this list.
- GitHub Actions: `go vet`, `go test ./...`, build.
- Exit: CI green on an empty-but-real skeleton with a passing health test.

### M1: Identity, businesses, authorization, audit

**Deliverable:** A signed-in user can create a business, invite a member, and every action is authorized and audited.

- Migrations: `businesses`, `memberships` (UNIQUE user_id+business_id), `audit_events` (append-only via grants).
- JWT middleware verifying Supabase tokens against the project JWKS.
- `internal/authz/matrix.go` from architecture section 9, with a test that walks every (role, action) cell.
- Middleware chain order from architecture section 11. Response envelope and error codes.
- Invariants as tests: cannot change own role, cannot remove the last owner, 404 vs 403.
- Needs from owner: a Supabase project and its URL (JWKS endpoint).
- Exit: authz matrix test, ownership-leak tests (Review Focus 4), audit rows for allowed and denied calls.

### M2: Ledger and CSV import

**Deliverable:** Upload a bank CSV, get deduplicated, categorized transactions.

- Migrations: `financial_accounts`, `transactions` (UNIQUE provider+account+provider_txn_id; CSV rows get a deterministic hash id).
- Money type (`kobo int64`) with parse and format helpers.
- Nigerian-format CSV parser with row-level errors (Review Focus 3).
- Rule-based categorizer (keywords for POS settlement, payroll, rent, electricity, airtime/data, transfers, supplier). Deterministic, versioned rules. No LLM.
- Cursor pagination for transaction listing.
- Exit: golden-file CSV tests, re-import idempotency test (Review Focus 2).

### M3: Jobs and Mono sandbox sync

**Deliverable:** A Mono sandbox account links and syncs through the job queue, exactly once.

- Migration: `jobs` with `lease_expires_at`. Claim with `FOR UPDATE SKIP LOCKED`, heartbeat, reaper, backoff with jitter, dead state.
- Provider interface; Mono sandbox adapter (link via Mono Connect, fetch transactions, HMAC-verified webhook).
- `sync_provider` job with the idempotency key from architecture section 10.
- Needs from owner: a Mono account and sandbox keys (owner creates the account).
- Exit: kill-the-worker test (Review Focus 5), duplicate-webhook test (Review Focus 2).

### M4: Baseline forecast and backtest

**Deliverable:** A 30-day cash forecast with a quantile band, proven against a naive baseline.

- `Forecaster` interface. Naive forecaster (same weekday last week). Baseline forecaster (weekday-seasonal net flow with residual-quantile band, scheduled known items such as payroll and rent applied explicitly).
- Rolling-origin backtest harness reporting MAE and WAPE for both, per horizon, written to a report.
- Immutable input snapshot with hash, model version, `forecast_runs` and `forecast_points` tables.
- Insufficient-history rule (Review Focus 1).
- Exit: baseline beats naive on seeded data, or the report says honestly that it does not. Report committed under `docs/`.

### M5: Alerts, charts API, demo mode

**Deliverable:** Low-balance alert and the six chart series, plus a one-call demo business.

- Danger-zone rule: forecast lower bound below the operating reserve. `alerts` table; `run_forecast` and `evaluate_danger_zone` jobs.
- Chart endpoints returning pre-shaped series (architecture section 19 rules): cash position, forecast with band and reserve line, cash flow, categories, forecast accuracy from real backtest output, invoice aging deferred if invoices are not in this slice.
- `internal/demo`: deterministic seeded Nigerian SME (seeded random, fixed clock) and `POST /api/v1/demo/business`.
- Exit: empty-business behavior (Review Focus 7), charts match recomputed values in tests.

### M6: Flutter app

**Deliverable:** Android app on the API: sign in, demo business, dashboard, forecast chart with band, transactions list, alerts.

- Preview without Android Studio: the installed VS Code extension Mobile Preview (lirobi.phone-preview) can frame the Flutter web build (`flutter run -d web-server`) for quick layout checks. It does not exercise native behavior (secure storage, keyboard, scroll feel), so a real Android device over USB (needs only the SDK command-line tools, not the full Android Studio IDE) or an emulator is still used before M6 exit.
- Screens from the prototype: onboarding, home, forecast, alerts, transactions, settings.
- Secure token storage, API client with the response envelope, loading, empty, and error states, offline retry.
- `fl_chart` rendering API series only; no client-side math.
- Exit: golden or widget tests for each state, manual run on an Android emulator or device.

### M7: Deploy and demo polish

**Deliverable:** Live demo URL and a reproducible README.

- Dockerfile for the API, Render service, Neon production branch, env documented in `.env.example`.
- Cold-start handling (Review Focus 6), Sentry wired, security pass by a separate reviewer agent, `docs/SECURITY_LOG.md` entries.
- README with architecture diagram, backtest report, and screen recordings.
- Exit: end-to-end run from a clean clone using only the README.

## Out of this slice

Chat and every other Lane 2 feature, Lane 1 ML, Redis, TimescaleDB, invoices and scenario simulator (add after M5 if time allows), live Mono, iOS, extra providers, the observability stack.

## Risks

- **Forecast quality on small data.** Mitigated by the insufficient-history rule and the honest backtest report.
- **Mono sandbox may not match real Nigerian narration quality.** Categorizer rules are tested on the seeded and CSV formats; revisit when real data exists.
- **Free host sleep and Neon free-tier limits.** Handled in M7; verify limits at deploy time.
- **Solo bandwidth across Go and Flutter.** Backend milestones come first so the app is built against a stable API.

## Decisions needed from the owner before M1

1. Approve milestone order and scope.
2. Create a Supabase project (free) and share its project URL.
3. Platforms: Android and iOS are both wanted. Android ships first. iOS builds need macOS (a Mac, or a cloud Mac build service) and installing on real iPhones or publishing needs a paid Apple developer account; Google Play has a one-time registration fee. These are real costs that the free-tier rule cannot avoid for public store distribution, so the free path is: Android APK plus a web build for demos, stores later. Verify current fees before deciding.
4. Create a Mono account for sandbox keys before M3.
