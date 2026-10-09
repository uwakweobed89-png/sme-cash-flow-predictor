# TODO

## Open
- [ ] Owner reviews the slice roadmap (docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md)
- [ ] Owner approves M1 member-change invariants and supplies the Supabase signing-key type (M1 plan)
- [ ] Decide iOS path (Mac or cloud build, Apple developer fee) before M6
- [ ] Owner creates a free Supabase project (needed for M1) and a Mono account (needed for M3)
- [ ] Decide Flutter version (Go 1.27.0 installed, M0 skeleton built on branch m0-skeleton)
- [ ] Build the backtest harness and seeded Nigerian SME demo data
- [ ] Ask Mono directly whether a forecasting app qualifies for live access

- [ ] Pick the Phase 2 chatbot LLM provider after reading its data terms

## From the M0 final review (carry into M1)
- [ ] Neon cold start: bounded retry with backoff at boot and set MaxConnIdleTime below the suspend window (unverified, Neon never tested)
- [ ] /readyz hits the DB every call: cache the result for a few seconds; point Render health checks at /healthz
- [ ] Recover: log a truncated panic value plus stack; skip the envelope if headers were already written; add a test through server.New that a panic route returns a request_id
- [ ] 405 uses code bad_request: add method_not_allowed to the spec or note it; HEAD /healthz returns 405 (uptime pingers use HEAD)
- [ ] Shutdown: call stop() right after ctx.Done so a second SIGTERM works; a Shutdown timeout is reported as a misleading fatal
- [ ] Validate Port (1-65535) and URL schemes in config.Load; reject sslmode=disable when APP_ENV=production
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

## Deferred
- [ ] Redis (cache, rate limits) when more than one API instance runs
- [ ] TimescaleDB when time-series volume justifies it
- [ ] Python/FastAPI ML service when the model outgrows a Go baseline
- [ ] Full observability stack (OpenTelemetry, Prometheus, Grafana, Loki)
- [ ] Additional providers (Plaid, Yodlee, QuickBooks, Xero)
- [ ] Separate worker deployment (needs paid hosting)
- [ ] Legal review of CBN open banking and NDPA obligations before selling
