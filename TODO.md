# TODO

## Open
- [ ] Review the Google AI Studio prototype once the owner shares it
- [ ] Write the vertical-slice plan and get approval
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
