# M5: Alerts, Charts API, Demo Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After a forecast run is stored, the API raises (or clears) a low-balance alert against the business's operating reserve; five chart endpoints return pre-shaped series; and one call creates a deterministic demo business that shows all of it.

**Architecture:** `forecastrun` gains an on-create hook; the hook enqueues an `evaluate_danger_zone` job (new `alerts` package) in the same transaction as the run. A `run_forecast` job, chained after `sync_provider`, stores the run. `charts` is a read-only package that shapes series in SQL and Go (integers only) and reuses `forecastrun.Latest` and `forecast.Backtest`. `demo` seeds a business through the same ledger insert path as a provider sync, in one transaction.

**Tech Stack:** Go 1.27, chi, pgx v5, goose, google/uuid, testcontainers-go. No new third-party dependencies.

**Spec:** `docs/MASTER_ARCHITECTURE.md` sections 10 (job types and idempotency keys), 11 (routes), 19 (chart rules, endpoints). Roadmap: `docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md` (M5, Review Focus 7). Depends on M4 (merged to local master, head `a367b61`).

## Global Constraints

- Money is `int64` kobo plus currency `NGN`. No floats in any money path; shares are integer basis points that sum to exactly 10000.
- A forecast line is never returned without its lower and upper band. Every forecast-based response carries `experimental: true` until a model beats the benchmarks on real data (see `docs/forecast-backtest.md`).
- The danger zone is measured against the operating reserve, not zero.
- The API returns pre-shaped series; Flutter does no aggregation.
- Every route declares its action (existing actions only: `view_alerts`, `acknowledge_alert`, `view_charts`, `edit_business_settings`). Strangers get the uniform 404; a missing role permission gets 403 and a denied audit row.
- Every state-changing request writes an audit event, allowed or denied. Job-made changes write one with `RequestID: "job:<id>"`.
- Job rules from M3 hold: every job has a timeout, jittered backoff, a fixed-class `last_error` (use `jobs.Opaque` and `jobs.Permanent`), and an idempotency key.
- Responses never carry stack traces, SQL or internal paths; the cause is logged server-side.
- Work on branch `m5-alerts-charts-demo` from master. Before merge a separate reviewer agent (model `sonnet`, owner rule: no Opus subagents) runs a hostile review and security pass; confirmed findings go to `docs/SECURITY_LOG.md`.
- `go build ./... && go vet ./... && go test -count=1 -p 2 ./...` passes before every commit. Docker Desktop must be running for DB tests. Check any library API with `go doc` before use.

## Owner decisions (answer before Task 1)

1. **Operating reserve.** There is no reserve in the schema today. Proposal: `businesses.operating_reserve_kobo`, default 0, set by owner or admin through the existing `PATCH /businesses/{id}`. With 0 the alert means "could go below zero". Alternative: derive a default (for example 14 days of average outflow). Recommended: the explicit column, no derived default, because a derived default is another number nobody chose.
2. **Run as whom.** The `run_forecast` job acts as the sync connection's `created_by` and re-checks that user's role when it runs (a removed or demoted user makes the job permanently fail; no authorization bypass is added).
3. **Demo route.** `POST /api/v1/demo/business` has no business to authorize against, so like `POST /businesses` it needs authentication only, plus a per-user rate limit. One live demo business per user (partial unique index); a second call returns the existing one.
4. **Touches existing code.** Task 1 extends `business.Update` (settings) and Task 8 extracts a `CreateTx` from `business.Service.Create`. Both are additive but sit on M1 authz-adjacent code, so they are flagged for your review before merge.
5. **Accuracy chart honesty.** It reports the baseline against predict-zero and trailing-mean on the business's own history and says plainly when the baseline does not win. Confirm you want that shown to users.

## Access control matrix

| Resource and action | owner | admin | accountant | viewer | stranger |
|---|---|---|---|---|---|
| List alerts (`view_alerts`) | read | read | read | read | 404 |
| Acknowledge alert (`acknowledge_alert`, existing cell, do not change) | allow | allow | per matrix | per matrix | 404 |
| Charts (`view_charts`) | read | read | read | read | 404 |
| Set operating reserve (`edit_business_settings`) | allow | allow | 403 | 403 | 404 |
| Create demo business | any authenticated user, for themselves | | | | 401 if anonymous |

## Review Focus

1. **Empty business (Tasks 5 to 7):** every chart endpoint returns 200 with `state: "empty"` (or `no_forecast`, `insufficient_history`) and empty arrays, never a flat run of zero points, a 404 or a 500.
2. **Out-of-order evaluation (Task 2):** an older run evaluated after a newer one must not overwrite the alert; only the latest 30-day run decides.
3. **Another business's alert id (Task 4):** acknowledging it returns the uniform 404 and changes nothing.
4. **Alert flapping (Task 2):** an acknowledged alert stays acknowledged while the breach persists, resolves when the breach clears, and a later breach opens a fresh alert.
5. **Retention versus alerts (Task 1):** a resolved alert that names a pruned run must not make `prune_forecasts` fail (no foreign key from `alerts` to `forecast_runs`, tested).
6. **Charts agree with the forecast (Task 5):** the last cash-position point equals the run's `opening_balance_kobo` when `as_of` matches, and soft-deleted accounts count in neither.

## File Structure

```text
migrations/00007_alerts_reserve_demo.sql   alerts table, businesses.operating_reserve_kobo, businesses.is_demo
internal/business/                         modify: reserve in model, Update, PATCH; CreateTx extracted
internal/forecastrun/hook.go               WithOnCreate; History accessor
internal/forecastrun/job.go                run_forecast: JobType, Spec, JobPayload, handler, enqueue helper
internal/alerts/rule.go                    FindBreach (pure)
internal/alerts/service.go                 EvaluateRun, List, Acknowledge
internal/alerts/job.go                     evaluate_danger_zone: JobType, Spec, handler
internal/alerts/handlers.go                GET /alerts, POST /alerts/{id}/ack
internal/providersync/chain.go             EnqueueForecastAfter(next, pool, queue)
internal/charts/                           service.go (state, shared types), cashposition.go, cashflow.go,
                                           categories.go, forecast.go, accuracy.go, handlers.go
internal/demo/                             profile.go (deterministic rows), service.go, handlers.go
internal/server/server.go, cmd/api/main.go modify: mount routes, register jobs, wire hook
docs/API_ALERTS_CHARTS.md                  response shapes for the app (M6)
```

---

### Task 1: Migration 00007 and the operating reserve

**Files:**
- Create: `migrations/00007_alerts_reserve_demo.sql`
- Modify: `internal/business/model.go`, `internal/business/service.go` (`Update`, selects), `internal/business/handlers.go` (PATCH body)
- Test: `internal/db/alerts_schema_test.go`, `internal/business/reserve_test.go`

**Interfaces:**
- Produces: table `alerts(id, business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo, acknowledged_by, acknowledged_at, resolved_at, created_at, updated_at)`; `kind IN ('low_balance')`, `severity IN ('warning','critical')`, `status IN ('open','acknowledged','resolved')`; partial unique index on `(business_id, kind) WHERE status <> 'resolved'`; **no foreign key on `forecast_run_id`** (comment why); `UNIQUE (id, business_id)`. `businesses.operating_reserve_kobo bigint NOT NULL DEFAULT 0 CHECK (BETWEEN 0 AND 10000000000000)`; `businesses.is_demo boolean NOT NULL DEFAULT false`; unique index `businesses_one_demo_per_user_idx ON businesses (created_by) WHERE is_demo AND deleted_at IS NULL`.
- Produces: `business.Business.OperatingReserveKobo int64` (`json:"operating_reserve_kobo"`); `Update(ctx, c, id, UpdateInput{Name *string, OperatingReserveKobo *int64})` replacing the name-only signature.

- [ ] **Step 1: Write failing tests.** `TestAlertsSchemaOneActiveAlertPerBusinessKind` (second non-resolved insert fails, insert after resolving succeeds); `TestPruneSucceedsWhenAResolvedAlertNamesThePrunedRun` (age runs 40 days, resolved alert row with that run id, `prune_forecasts` removes the run); `TestUpdateReserveRequiresOwnerOrAdminAndWritesAudit` (accountant 403 with denied audit, admin 200 with before/after audit); `TestReserveRejectsNegativeAndOverRange`; `TestUpdateNameOnlyStillWorks` (existing behaviour unchanged).
- [ ] **Step 2: Run them; expect FAIL** (`go test ./internal/db/ ./internal/business/ -run 'Alerts|Reserve|UpdateName'`).
- [ ] **Step 3: Write the migration** (Up and Down; Down drops index, alerts, then columns) and extend `business` (additive: existing name rule unchanged; the PATCH body rejects unknown fields and requires at least one field).
- [ ] **Step 4: Run the new tests and the whole `internal/business` package; expect PASS.**
- [ ] **Step 5: Commit** `feat(business): add operating reserve and alerts table`.

### Task 2: The danger-zone rule and alert evaluation

**Files:**
- Create: `internal/alerts/rule.go`, `internal/alerts/service.go`
- Modify: `internal/forecastrun/hook.go` (new), `internal/forecastrun/service.go` (call the hook inside the creating transaction)
- Test: `internal/alerts/rule_test.go`, `internal/alerts/service_test.go`, `internal/forecastrun/hook_test.go`

**Interfaces:**
- Consumes: `forecastrun.Point` (`BalanceLowerKobo`, `BalanceMedianKobo`, `Day`), table `alerts`, `businesses.operating_reserve_kobo`.
- Produces: `alerts.Breach{Day time.Time; Severity string; LowerKobo, MedianKobo int64}`; `func FindBreach(points []forecastrun.Point, reserveKobo int64) (Breach, bool)`; `alerts.Alert` (all columns plus `Summary string`); `func NewService(pool *pgxpool.Pool) *Service`; `func (s *Service) EvaluateRun(ctx context.Context, runID uuid.UUID, requestID string) error`; in forecastrun: `func (s *Service) WithOnCreate(fn func(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, horizonDays int) error) *Service`.

Rule: the breach day is the first point whose `BalanceLowerKobo < reserveKobo`; severity is `critical` when some point's `BalanceMedianKobo < reserveKobo`, else `warning`; the reported amounts are those of the breach day. Only runs with `horizon_days = 30` that are still the latest 30-day run (ordering `as_of DESC, created_at DESC, id DESC`, same as `Latest`) are evaluated; anything else returns nil without writing.

- [ ] **Step 1: Write failing tests.** Rule: `TestFindBreachNoneWhenLowerStaysAtOrAboveReserve` (equal is not a breach), `TestFindBreachFirstDayAndWarningSeverity`, `TestFindBreachCriticalWhenMedianBelowReserve`, `TestFindBreachAlreadyBelowOnDayOne`. Service: `TestEvaluateOpensOneAlertAndIsIdempotent`, `TestEvaluateRefreshesAnActiveAlertInsteadOfAddingOne`, `TestEvaluateResolvesWhenBreachClears`, `TestAcknowledgedAlertStaysAcknowledgedWhileBreachPersists`, `TestNewBreachAfterResolveOpensFreshAlert`, `TestOlderRunEvaluatedLateDoesNotOverwrite` (Review Focus 2), `TestNon30DayRunIsIgnored`, `TestEvaluateWritesAuditEventWithJobRequestID`. Hook: `TestOnCreateHookRunsInTheRunTransactionAndRollsBackWithIt` (hook error leaves no run), `TestRerunOfUnchangedDataDoesNotCallHook`.
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement.** `FindBreach` is pure. `EvaluateRun` runs in one transaction that locks the business row `FOR UPDATE`, loads the run and its points, applies the latest-run check, then upserts via `INSERT ... ON CONFLICT (business_id, kind) WHERE status <> 'resolved' DO UPDATE` (keeping `status` and acknowledgement fields) or sets `status='resolved', resolved_at=now()` on the active alert. `Summary` is built from integers only, plain sentence, for example "Your balance could fall below your reserve on 14 Nov 2026." Wire the hook call after `insertPoints` and before the audit write in `Run`.
- [ ] **Step 4: Run; expect PASS.** Mutation-check: make `FindBreach` use `<=`, drop the latest-run check, and drop the `ON CONFLICT` keep-status clause; each must fail a test.
- [ ] **Step 5: Commit** `feat(alerts): evaluate the low-balance rule per forecast run`.

### Task 3: Jobs: run_forecast, evaluate_danger_zone, and the chain

**Files:**
- Create: `internal/forecastrun/job.go`, `internal/alerts/job.go`, `internal/providersync/chain.go`
- Modify: `cmd/api/main.go` (register specs, set the hook)
- Test: `internal/forecastrun/job_test.go`, `internal/alerts/job_test.go`, `internal/providersync/chain_test.go`, `internal/server/forecast_pipeline_test.go`

**Interfaces:**
- Consumes: `jobs.Queue.Enqueue(ctx, tx, typ, payload, key, maxAttempts) (id, runs, err)`, `jobs.Spec`, `jobs.Permanent`, `jobs.Opaque`, `connections.SyncPayload{ConnectionID}`.
- Produces: `forecastrun.JobType = "run_forecast"`; `forecastrun.JobSpec` (timeout 10m, 3 attempts, backoff 30s to 10m); `forecastrun.JobPayload{BusinessID, RequestedBy uuid.UUID; HorizonDays int}`; `func (s *Service) NewJobHandler() jobs.Handler`; `func EnqueueRun(ctx context.Context, q *jobs.Queue, tx pgx.Tx, p JobPayload, day time.Time) error` with key `sha256("run_forecast:" + business + ":" + day(UTC, 2006-01-02) + ":" + horizon)`. `alerts.JobType = "evaluate_danger_zone"`; `alerts.JobSpec` (30s, 3 attempts, 10s to 5m); `alerts.JobPayload{RunID uuid.UUID}`; `func NewJobHandler(svc *Service) jobs.Handler`; `func EnqueueEvaluate(ctx, q, tx, runID) error` with key `sha256(runID)`. `providersync.EnqueueForecastAfter(next jobs.Handler, pool *pgxpool.Pool, q *jobs.Queue) jobs.Handler`.

Handler outcomes for `run_forecast`: success or `ErrInsufficientHistory` or `ErrRunLimitToday` or `ErrTooManyRuns` complete the job (log the class, nothing to retry); `ErrNotFound`, `ErrForbidden` and `authz.ErrNoMembership` are `jobs.Permanent` ("requesting user no longer allowed"); anything else is `jobs.Opaque(err, "forecast run failed")` and retries. Malformed payload (unknown fields) is `Permanent`.

- [ ] **Step 1: Write failing tests.** `TestRunForecastJobStoresARunAndEnqueuesEvaluation`, `TestRunForecastJobWithDemotedUserDiesPermanently`, `TestRunForecastJobInsufficientHistoryCompletesWithoutRun`, `TestRunForecastJobDailyLimitCompletesWithoutRetry`, `TestRunForecastEnqueueKeyIsStablePerDay`, `TestEvaluateJobUnknownRunIsPermanent`, `TestEvaluateJobMalformedPayloadIsPermanent`, `TestChainEnqueuesRunForecastOnlyAfterSyncSucceeds` (sync error enqueues nothing), `TestChainUsesConnectionCreatorAsRequestedBy`. End to end: `TestSyncThenForecastThenAlertThroughTheWorker` (fake provider rows, worker runs three jobs, an open alert exists).
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement** the handlers per the outcomes above; `main.go` registers the two new specs next to `providersync.JobType`, wraps the sync handler with `EnqueueForecastAfter`, and sets `forecastrun.NewService(pool).WithOnCreate(...)` to call `alerts.EnqueueEvaluate` for horizon 30 only.
- [ ] **Step 4: Run; expect PASS.** Mutation-check: make the handler retry on `ErrInsufficientHistory`, and drop the horizon-30 filter in the hook.
- [ ] **Step 5: Commit** `feat(jobs): run forecasts after sync and evaluate alerts`.

### Task 4: Alert routes

**Files:**
- Create: `internal/alerts/handlers.go`
- Modify: `internal/server/server.go` (mount under `/businesses/{business_id}`)
- Test: `internal/alerts/handlers_test.go`, `internal/server/alerts_integration_test.go`

**Interfaces:**
- Consumes: `authz.Require(lookup, auditor, logger, action)`, `httpx.WriteJSON`, `httpx.WriteError`.
- Produces: `func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router)`; `GET /alerts?status=open|acknowledged|resolved` (default: open and acknowledged, newest first, cap 100); `POST /alerts/{alert_id}/ack` (empty JSON body, 200 with the alert, idempotent on an already acknowledged alert); `func (s *Service) List(ctx, businessID uuid.UUID, statuses []string) ([]Alert, error)`; `func (s *Service) Acknowledge(ctx, c Caller, businessID, alertID uuid.UUID) (Alert, error)`.

- [ ] **Step 1: Confirm the existing matrix cells** for `view_alerts` and `acknowledge_alert` in `internal/authz/matrix.go`; do not change them. Record which roles may acknowledge in the table above if it differs.
- [ ] **Step 2: Write failing tests.** `TestListAlertsRolesAndStrangers`, `TestAckAnotherBusinessAlertIs404AndChangesNothing` (Review Focus 3: body equals the unknown-id body), `TestAckByViewerIs403WithDeniedAudit`, `TestAckIsIdempotentAndKeepsFirstAcknowledger`, `TestAckResolvedAlertIs409`, `TestAckMalformedAlertIdIs404`, `TestListStatusFilterRejectsUnknownValue` (400), `TestAckWritesAuditRow`.
- [ ] **Step 3: Run; expect FAIL.**
- [ ] **Step 4: Implement.** Every query filters `business_id = $1 AND id = $2`; acknowledge locks the alert row `FOR UPDATE`, re-reads the caller's role in the transaction (same `requireRole` pattern as `forecastrun`), and audits with entity type `alert`.
- [ ] **Step 5: Run; expect PASS. Commit** `feat(alerts): list and acknowledge routes`.

### Task 5: Chart foundation, cash position, cash flow

**Files:**
- Create: `internal/charts/service.go`, `cashposition.go`, `cashflow.go`, `handlers.go`
- Modify: `internal/server/server.go`
- Test: `internal/charts/cashposition_test.go`, `internal/charts/cashflow_test.go`, `internal/server/charts_integration_test.go`

**Interfaces:**
- Produces: `type State string` with `StateOK="ok"`, `StateEmpty="empty"`, `StateNoForecast="no_forecast"`, `StateInsufficientHistory="insufficient_history"`; `func NewService(pool *pgxpool.Pool, forecasts *forecastrun.Service) *Service`; `func (s *Service) WithClock(now func() time.Time) *Service`; `func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, limit func(http.Handler) http.Handler) func(chi.Router)` mounted at `/charts`; `CashPosition{State, Currency string; Points []BalancePoint{Day time.Time; BalanceKobo int64}}` from `CashPosition(ctx, businessID uuid.UUID, days int)`; `CashFlow{State, Currency string; Period string; Periods []FlowPeriod{Start time.Time; InflowKobo, OutflowKobo, NetKobo int64}}` from `CashFlow(ctx, businessID uuid.UUID, period string, periods int)`.

Definitions: the series ends on `asOf` = yesterday UTC (the day a run made now would use). `GET /charts/cash-position?days=90` (7 to 365): end-of-day balance of live accounts, opening balances included, one point per day. `GET /charts/cash-flow?period=week|month&periods=12` (1 to 24): weeks start Monday UTC; `OutflowKobo` is a positive magnitude; empty periods inside the range appear with zeros, but a business with no transactions at all is `empty` with no periods. Unknown query values are 400, never silently defaulted. Both routes sit behind `view_charts` and the same per-user limiter style as forecasts.

- [ ] **Step 1: Write failing tests.** `TestCashPositionEmptyBusinessIsEmptyState` (Review Focus 1), `TestCashPositionLastPointEqualsLedgerBalance`, `TestCashPositionExcludesSoftDeletedAccounts`, `TestCashPositionDaysBounds` (6 and 366 are 400), `TestCashFlowWeekBucketsStartMonday`, `TestCashFlowOutflowIsPositiveAndNetIsSigned`, `TestCashFlowMonthBoundaries`, `TestChartsStrangerIs404ViewerIs200`, `TestChartsRateLimitedPerUser`.
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement** with `generate_series` joined to a per-day sum in one statement (one snapshot, same pattern as `loadHistory`); `sum(...)::bigint` so overflow errors instead of wrapping, mapped to a generic 500.
- [ ] **Step 4: Run; expect PASS. Commit** `feat(charts): cash position and cash flow series`.

### Task 6: Categories and forecast charts

**Files:**
- Create: `internal/charts/categories.go`, `internal/charts/forecast.go`
- Modify: `internal/charts/handlers.go`
- Test: `internal/charts/categories_test.go`, `internal/charts/forecast_test.go`

**Interfaces:**
- Consumes: `forecastrun.Service.Latest(ctx, forecastrun.Caller, businessID, horizon) (forecastrun.Run, error)`, `forecastrun.AllowedHorizons`.
- Produces: `Categories{State, Currency, Direction string; Days int; Items []CategoryShare{Category string; TotalKobo int64; ShareBPS int}}` from `Categories(ctx, businessID, days int, direction string)` (`direction` is `out` or `in`, default `out`; `days` 7 to 365, default 30; top 6 categories plus `other`; largest-remainder rounding so shares sum to exactly 10000). `ForecastChart{State, Currency string; Experimental bool; AsOf time.Time; HorizonDays, StaleDays int; ReserveKobo int64; FirstBreachDay *time.Time; Actual []BalancePoint; Forecast []ForecastPoint{Day time.Time; LowerKobo, MedianKobo, UpperKobo int64}}` from `Forecast(ctx, caller forecastrun.Caller, businessID uuid.UUID, horizon int)`. `Actual` is the last 30 days of balance up to `as_of`. `Experimental` is always true.

- [ ] **Step 1: Write failing tests.** `TestCategoriesSharesSumToExactly10000`, `TestCategoriesTopSixPlusOther`, `TestCategoriesOutAndInSeparate`, `TestCategoriesEmptyBusinessIsEmpty`, `TestForecastChartNeverReturnsAPointWithoutBand` (lower <= median <= upper on every point), `TestForecastChartNoRunIsNoForecastStateWithEmptyArrays`, `TestForecastChartCarriesReserveAndBreachDay` (matches `alerts.FindBreach` for the same run), `TestForecastChartActualEndsOnAsOf`, `TestForecastChartAlwaysExperimental`, `TestForecastChartBadHorizon400`.
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement.** `FirstBreachDay` calls `alerts.FindBreach` so the chart and the alert can never disagree.
- [ ] **Step 4: Run; expect PASS. Commit** `feat(charts): category breakdown and forecast series`.

### Task 7: Forecast accuracy chart

**Files:**
- Create: `internal/charts/accuracy.go`
- Modify: `internal/forecastrun/hook.go` (add `History`), `internal/charts/handlers.go`
- Test: `internal/charts/accuracy_test.go`, `internal/forecastrun/history_test.go`

**Interfaces:**
- Consumes: `forecast.Backtest(profile string, series []DailyFlow, models []Forecaster) (BacktestResult, error)`, `forecast.Baseline{}`, `forecast.Naive{}`, `forecast.Zero{}`, `forecast.TrailingMean{}`, `forecast.MinHistoryDays`.
- Produces: `func (s *Service) History(ctx context.Context, businessID uuid.UUID) (history []forecast.DailyFlow, balanceKobo int64, asOf time.Time, err error)` (read-only wrapper over `loadHistory`, no role check; the route middleware authorizes, as the ledger reads do). `Accuracy{State, Currency string; Experimental bool; Origins int; Models []ModelAccuracy{Model string; HasBand bool; OverallCumMAEKobo int64; Horizons []HorizonAccuracy{Horizon int; CumMAEKobo int64; CoverageBPS int}}; BaselineBeatsZero bool; Note string}` from `Accuracy(ctx, businessID uuid.UUID)`. The state is `insufficient_history` when fewer than `MinHistoryDays + 30` days of history exist. Rounding to integers happens once, in the chart layer. `Note` is fixed copy saying the scores come from this business's own past data and are not a promise. `BaselineBeatsZero` is computed in Go from the overall cumulative error so the app never compares.

- [ ] **Step 1: Write failing tests.** `TestAccuracyInsufficientHistoryState`, `TestAccuracyMatchesBacktestOnSeededProfile` (feed `forecast.SteadyRetail.Generate()` through ledger rows and compare to a direct `forecast.Backtest` call, after rounding), `TestAccuracyBaselineBeatsZeroFlagFollowsScores` (both outcomes, using a stub forecaster list), `TestAccuracyAlwaysExperimental`, `TestAccuracyEmptyBusinessIsEmpty`, `TestHistoryMatchesLoadHistoryAndExcludesDeletedAccounts`.
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement.** Also add a benchmark-style test (`-run` only, no timing assertion) and record in the PR notes how long one 365-day accuracy call takes; if it exceeds about 250 ms, tighten the limiter on this route.
- [ ] **Step 4: Run; expect PASS. Commit** `feat(charts): forecast accuracy from the backtest`.

### Task 8: Demo mode

**Files:**
- Create: `internal/demo/profile.go`, `internal/demo/service.go`, `internal/demo/handlers.go`
- Modify: `internal/business/service.go` (extract `CreateTx`), `internal/server/server.go`, `cmd/api/main.go`
- Test: `internal/demo/profile_test.go`, `internal/demo/service_test.go`, `internal/server/demo_integration_test.go`

**Interfaces:**
- Consumes: `ledger.Service.InsertProviderRows(ctx, tx, businessID, accountID, rows)`, `ledger.ProviderRow{ExternalID, PostedOn, AmountKobo, Narration}`, `forecastrun.Service.Run`, `alerts.Service.EvaluateRun`.
- Produces: `business.Service.CreateTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, requestID, name string) (Business, error)` (same name rules, per-user cap of 10 and audit as `Create`, which becomes a thin wrapper); `demo.Rows(seed uint64, end time.Time, days int) []ledger.ProviderRow` (pure, deterministic); `func NewService(pool *pgxpool.Pool, businesses *business.Service, ledger *ledger.Service, forecasts *forecastrun.Service, alerts *alerts.Service) *Service`; `func (s *Service) WithClock(now func() time.Time) *Service`; `func (s *Service) Create(ctx context.Context, userID uuid.UUID, requestID string) (business.Business, created bool, err error)`; route `POST /api/v1/demo/business` (authn, per-user limiter of 3 a minute, empty body) answering 201 when created and 200 with the existing demo business otherwise.

Data: 180 days ending yesterday (UTC, from the clock), a fixed seed, a few sales credits and expense debits a day, payroll on the 28th and rent on the 1st, narrations that the M2 categorizer maps to at least five distinct categories, external ids `demo-YYYYMMDD-n`, opening balance and `operating_reserve_kobo` chosen (tuned once, then fixed as constants) so the seeded business ends with exactly one open `low_balance` alert. Creation is one transaction (business with `is_demo=true`, owner membership, account, rows, reserve); the forecast run and alert evaluation follow once it commits.

- [ ] **Step 1: Write failing tests.** `TestRowsAreDeterministicForSeedAndClock`, `TestRowsHaveAtLeastFiveCategoriesAfterCategorizing`, `TestRowsPassValidProviderRow`, `TestCreateBuildsOwnerBusinessAccountAndRows`, `TestCreateIsAtomicWhenRowInsertFails` (nothing left behind), `TestSecondCallReturnsTheSameBusiness200` and `TestConcurrentCallsCreateExactlyOne`, `TestDemoProducesStoredRunAndOneOpenAlert`, `TestDemoCountsTowardBusinessCapButNotRowCeilingAbuse` (11th business is refused as today), `TestDemoAnonymousIs401`, `TestDemoBusinessIsPrivateToItsCreator` (another user gets 404 on its id), `TestDemoRateLimited`. Existing `business` Create tests must still pass unchanged.
- [ ] **Step 2: Run; expect FAIL.**
- [ ] **Step 3: Implement.** Row amounts are integers drawn from `math/rand/v2` PCG seeded by the constant; no `time.Now()` inside `Rows`.
- [ ] **Step 4: Run; expect PASS.** Mutation-check the idempotency (drop the partial unique index handling) and atomicity tests.
- [ ] **Step 5: Commit** `feat(demo): one-call deterministic demo business`.

### Task 9: Docs, empty-state sweep, review and merge gate

**Files:**
- Create: `docs/API_ALERTS_CHARTS.md`
- Modify: `CHANGELOG.md`, `PROJECT_STATUS.md`, `TODO.md`, `docs/SECURITY_LOG.md`
- Test: `internal/server/m5_empty_business_test.go`

- [ ] **Step 1: Write the sweep test.** `TestEveryM5RouteOnAnEmptyBusiness`: a fresh business returns 200 with an empty or `no_forecast` state from each of the five chart routes and an empty alert list, and 404 for strangers on all of them (use `chi.Walk` to assert every new `{business_id}` route is covered, as the M1 authz walk does).
- [ ] **Step 2: Write `docs/API_ALERTS_CHARTS.md`**: every route, query parameter bound, state value, field, and the fixed copy. Mark `experimental` and the accuracy caveat.
- [ ] **Step 3: Verify the full suite** with Docker running (`go build ./... && go vet ./... && go test -count=1 -p 2 ./...`) and, once, `go test -race ./internal/alerts/ ./internal/charts/ ./internal/forecastrun/` (M3 and M4 never ran `-race`; record the result either way).
- [ ] **Step 4: Run the reviewer** (agent type `reviewer`, model `sonnet`): hostile review plus security pass over the whole branch, with the Review Focus list above and the access control matrix as its brief. Fix confirmed findings test-first, log them in `docs/SECURITY_LOG.md` with root cause and whether a standing rule would have prevented them, then run a scoped re-review of the fixes.
- [ ] **Step 5: Update status, TODO and CHANGELOG** (only what happened; mark unverified items, including Neon for migration 00007).
- [ ] **Step 6: Owner check, then merge** only on the owner's go-ahead. Manual verification the owner can run against Neon: sign in, `POST /demo/business` (expect 201, a business id), `GET /businesses/{id}/alerts` (expect one open `low_balance`), `GET .../charts/forecast` (expect `state: "ok"`, `experimental: true`, every point with lower, median and upper), `POST .../alerts/{id}/ack` (expect 200 and `status: "acknowledged"`), `GET .../charts/cash-flow?period=month` and `.../charts/categories` (expect non-empty items; shares sum to 10000), and the same GETs on a fresh empty business (expect `state: "empty"`).

## Not in this milestone

`notify_user` and push delivery, invoice aging (no invoices yet), scenarios and recommendations, a user-chosen alert threshold beyond the reserve, per-user alert preferences, the Mono adapter, and any model change (the baseline still does not beat predict-zero; the accuracy chart says so).
