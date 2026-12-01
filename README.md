# SME Cash Flow Predictor (Solvix)

Cash flow forecasting for Nigerian small businesses. It tracks the money coming in and going out of a
business, forecasts its cash balance up to 90 days ahead with an uncertainty range, and warns the owner
before cash drops below a safety amount they set.

Go backend, Flutter mobile app (Android first), PostgreSQL (Neon), Supabase Auth.

**Status: in progress.** The backend and the first app screens are built. Bank data comes from a sandbox
provider, CSV import and a seeded demo business; no live bank connection yet.

## What is built

- **Accounts and access**: Supabase sign-in verified in Go (ES256 JWKS), businesses with owner, admin
  and member roles, default-deny authorization in the API, and an audit log of access changes and
  denials.
  A test walks every `{business_id}` route and checks that a stranger gets the same 404 as a missing
  business.
- **Ledger**: bank accounts, transactions and CSV import. Money is stored as integer kobo, never floats.
  Provider rows are deduplicated and capped per sync.
- **Bank sync**: a provider interface (with a fake provider for tests), manual sync, and a webhook route
  that verifies the sender before queueing work.
- **Background jobs**: a Postgres job queue with leases, a reaper for stuck jobs, and a worker with
  heartbeat and clean shutdown.
- **Forecasts**: a weekday-median baseline with an 80 percent band, stored as immutable snapshots for
  fixed horizons up to 90 days, and refused when history is too short or stale.
- **Alerts**: a low-balance rule checked after each forecast run, with acknowledge, escalation and an
  audited history.
- **Charts**: cash position, cash flow, spending by category, the forecast series and forecast accuracy.
- **Demo mode**: one call creates a deterministic demo business with seeded Nigerian SME data.
- **Rate limiting** on the API, and config that refuses to start with unsafe or missing settings.

## Forecast honesty

The forecast is backtested against simple benchmarks (always zero, trailing mean, same weekday last week)
on invented data; see [`docs/forecast-backtest.md`](docs/forecast-backtest.md). On that data the baseline
clearly beats the naive same-weekday model but does not yet beat the best trivial benchmark. Real bank
data is untested. An LLM is never used to produce forecast numbers.

## Numbers

142 commits from 8 October to 5 November 2026. 167 Go files, 92 of them tests. Database tests run against
a throwaway Postgres in Docker. CI runs `go vet`, `go build`, `go test`, `flutter analyze` and
`flutter test` on every push to master and every pull request.

## Docs

- [`docs/MASTER_ARCHITECTURE.md`](docs/MASTER_ARCHITECTURE.md): the full design
- [`docs/API_FORECASTS.md`](docs/API_FORECASTS.md) and
  [`docs/API_ALERTS_CHARTS.md`](docs/API_ALERTS_CHARTS.md): API reference
- [`docs/SECURITY_LOG.md`](docs/SECURITY_LOG.md): findings from hostile reviews, what was fixed and what is still
  open
- [`PROJECT_STATUS.md`](PROJECT_STATUS.md): current state and what is still unverified

## Run locally

Needs Go 1.27 and Docker (for the DB tests).

```bash
cp .env.example .env   # fill in DATABASE_URL and SUPABASE_URL, never commit .env
go vet ./... && go build ./... && go test ./...
DATABASE_URL='...' SUPABASE_URL='https://x.supabase.co' go run ./cmd/api
curl -s localhost:8080/healthz ; curl -s localhost:8080/readyz
```

The API does not read `.env` itself; export the variables in your shell. A missing `DATABASE_URL` or
`SUPABASE_URL` exits with code 1 and a message naming it. If `DATABASE_URL` is a Neon pooled endpoint
(host contains `-pooler`), also set `MIGRATE_DATABASE_URL` to the direct endpoint, or migrations fail with
"prepared statement name is already in use".

The mobile app lives in [`mobile/`](mobile/README.md). Deploy files: `Dockerfile` and `render.yaml`.
