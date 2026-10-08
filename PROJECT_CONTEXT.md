# Project Context

## What this is
A mobile AI-powered cash flow predictor for Nigerian SMEs. Tracks business money in and out from bank
data, categorizes it, and forecasts cash position with a visible uncertainty range. Built as a portfolio
project that can also be sold.

## Architecture
Authoritative design: `docs/MASTER_ARCHITECTURE.md` (agreed baseline, reviewed 2026-10-08).
The MVP builds the reduced free-tier stack in section 14.1 of that doc.

## MVP stack
- Flutter mobile app
- Go modular monolith (API; worker loop runs inside the API process because Render has no free workers)
- Neon PostgreSQL (dev branch for development) as the single transactional source of truth
- Supabase Auth + Storage
- Baseline forecast inside Go, backtested against a naive baseline
- Mono sandbox, CSV import, and seeded demo mode for bank data
- Render free web service for hosting (sleeps after 15 min idle)

## AI features
Charts (Lane 3) ship in the MVP. The chatbot (Lane 2) is Phase 2, calls an LLM from Go, and runs on demo data only until the data-residency question is reviewed. ML (Lane 1) is later, in one shared Python service. See architecture section 19.

## Deferred, not dropped
Redis, TimescaleDB, the separate Python/FastAPI ML service, the full observability stack, extra providers
(Plaid, Yodlee, QuickBooks, Xero). Keep cache, rate limiting, and time-series reads behind small
interfaces so these can be added later.

## Standing constraints
- Free tiers only until there is a paying user.
- Neon is transactional truth; money is integer minor units plus currency; ids are UUIDs.
- Default deny authorization, enforced in the Go API, never in the mobile UI.
- An LLM must never produce forecast numbers. It may classify transaction text.
- One currency per business in the MVP.
- DB integration tests run against a throwaway Postgres in Docker.
- Demo mode with seeded Nigerian SME data is the portfolio centrepiece.

## External facts (checked 2026-10-08, recheck before relying on them)
- Mono sandbox is free and unbilled. Live needs a business account, compliance documents, and a paid plan
  (Basic NGN 50,000 per month, 100 accounts; 30-day trial capped at 5 accounts). No known category for an
  SME forecasting tool, so approval for live data is unconfirmed.
- Render free web services: 750 hours per month, spin down after 15 minutes idle, no free background workers.
- Nigerian rules to review with a lawyer before selling: CBN open banking guidelines (consent, governance
  and breach policies) and NDPA 2023 (NDPC registration for processors of major importance).
