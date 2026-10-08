# TODO

## Open
- [ ] Owner reviews the slice roadmap (docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md)
- [ ] Owner reviews M0 and M1 plans, approves M1 member-change invariants, chooses execution method
- [ ] Decide iOS path (Mac or cloud build, Apple developer fee) before M6
- [ ] Owner creates a free Supabase project (needed for M1) and a Mono account (needed for M3)
- [ ] Decide tooling versions (Go, Flutter) and scaffold `cmd/api`
- [ ] Build the backtest harness and seeded Nigerian SME demo data
- [ ] Ask Mono directly whether a forecasting app qualifies for live access

- [ ] Pick the Phase 2 chatbot LLM provider after reading its data terms

## Deferred
- [ ] Redis (cache, rate limits) when more than one API instance runs
- [ ] TimescaleDB when time-series volume justifies it
- [ ] Python/FastAPI ML service when the model outgrows a Go baseline
- [ ] Full observability stack (OpenTelemetry, Prometheus, Grafana, Loki)
- [ ] Additional providers (Plaid, Yodlee, QuickBooks, Xero)
- [ ] Separate worker deployment (needs paid hosting)
- [ ] Legal review of CBN open banking and NDPA obligations before selling
