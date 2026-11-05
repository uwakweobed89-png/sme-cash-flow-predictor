# Alerts, charts and demo API

Business routes live under `/api/v1/businesses/{business_id}` and need a Supabase bearer token. Amounts are integer kobo. Days are `YYYY-MM-DD` or RFC 3339 timestamps in UTC. Every series ends on yesterday (UTC), the day a forecast run made now would use.

**Charts and alerts are experimental.** The forecast behind them is a baseline that does not beat predicting zero on the invented backtest data (see `forecast-backtest.md`) and has never seen real data. The forecast and accuracy charts carry `experimental: true` and clients must not present them as a trusted forecast. An alert is a prompt to look at the numbers, not a prediction that cash will run out.

An unknown business, a business the caller does not belong to, and a malformed business id all return the same 404 (`not_found`).

## Roles

| Route | owner | admin | accountant | viewer | not a member |
|---|---|---|---|---|---|
| `GET /alerts` | yes | yes | yes | yes | 404 |
| `POST /alerts/{alert_id}/ack` | yes | yes | yes | 403 (audited) | 404 |
| `GET /charts/*` (all five) | yes | yes | yes | yes | 404 |
| `PATCH /` with `operating_reserve_kobo` | yes | yes | 403 (audited) | 403 (audited) | 404 |
| `POST /api/v1/demo/business` | any signed-in user (it creates the caller's own business) | | | | |

## Alerts

### `GET /alerts`

Optional `status`: exactly one of `open`, `acknowledged` or `resolved`. Without it the list holds `open` and `acknowledged` alerts. An unknown, empty, repeated or wrongly cased value is a 400 `invalid_request`.

Response: `{"alerts": [...]}`, an empty array when there are none. Each alert has `id`, `business_id`, `forecast_run_id`, `kind` (only `low_balance` today), `severity` (`warning` or `critical`), `status`, `first_breach_day`, `reserve_kobo`, `lower_kobo`, `median_kobo`, `acknowledged_by`, `acknowledged_at`, `acknowledged_severity` (the severity the acknowledger saw, null until acknowledged), `resolved_at`, `created_at`, `updated_at` and `summary`.

A `low_balance` alert opens when the forecast band's lower balance falls below the operating reserve (equal is not a breach) on a day of the 30 day run. `first_breach_day` is the first such day; `lower_kobo` and `median_kobo` are the band values on that day. `severity` is `critical` when the median balance is below the reserve on any day of the run, otherwise `warning`. A business has at most one unresolved alert. It resolves on its own when a later forecast no longer breaches.

An acknowledged alert stays acknowledged while the breach persists. It reopens (back to `open`, acknowledgement cleared) only when a later forecast raises the severity above `acknowledged_severity`. Flapping between warning and critical after an acknowledgement at critical does not reopen it.

### `POST /alerts/{alert_id}/ack`

Body: `{"expected_severity": "warning" | "critical"}`, required: the severity the user saw when they decided to acknowledge. Unknown fields, a missing or other value (wrong case included) are a 400 `invalid_request`.

| Status | Meaning |
|---|---|
| 200 | The alert is `acknowledged` at the severity it had. Repeating the call returns the same alert and keeps the first acknowledger, timestamp and severity, whatever `expected_severity` says; it writes no second audit row. |
| 400 | `invalid_request`: the body is missing, malformed or has an invalid `expected_severity`. |
| 403 | The caller is a viewer. The denial is audited. |
| 413 | `payload_too_large`: the body is over 1 MiB. |
| 404 | Unknown business, not a member, an unknown alert id, a malformed alert id, or an alert that belongs to another business (all the same body). |
| 409 | `conflict`: the alert is already `resolved`. |
| 409 | `severity_changed`: the alert is open and its severity is no longer `expected_severity`. Nothing was changed or audited. `error.details.alert` holds the alert as it is now; show it and ask again. |

## Charts

All five routes are `GET`, take only the query parameters listed (an unknown or repeated parameter is a 400 `invalid_request`) and return 200 with a `state` and `currency` (`NGN`). Nothing is written or audited.

Rate limit: 60 reads a minute per user (a burst of 20, then one a second), shared by all five chart routes. Beyond it: 429 `rate_limited` with `Retry-After`. Another user is not affected.

`state` values:

| State | Meaning |
|---|---|
| `ok` | The series is drawn. |
| `empty` | The business has no transactions in a live account. Arrays are empty, never null. |
| `no_forecast` | (forecast chart) No stored run exists for the horizon. |
| `insufficient_history` | (accuracy chart) Fewer days of history than a backtest needs. |

### `GET /charts/cash-position?days=90` or `?from=2022-03-01&to=2022-03-31`

Two ways to choose the window, never both (the server answers 400 `invalid_request` if they are mixed):
- `days`: whole number from 7 to 365, default 90. The last `days` days ending yesterday UTC.
- `from` and `to`: dates written `YYYY-MM-DD`, both required together. Every day from `from` to `to`, both included. `to` must not be after yesterday UTC, `from` must not be after `to` or before 2000-01-01, and the window covers at most 366 days. This is how a client reads any month or year of a business's history, however old.

Response: `state`, `currency`, `points` (each `day`, `balance_kobo`, the end of day balance of all live accounts) and `first_day` (the date of the business's earliest transaction on a live account, or `null` when it has none, so a client knows how far back the history goes). A window that ends before the first transaction is `empty` but still names `first_day`. Days before the first transaction inside a window hold the opening balance.

### `GET /charts/cash-flow?period=week&periods=12`

`period`: `week` (Monday start, UTC) or `month`, default `week`. `periods`: whole number from 1 to 24, default 12. Response: `state`, `currency`, `period`, `periods` (each `start`, `inflow_kobo`, `outflow_kobo` as a positive magnitude, `net_kobo` signed). The last period contains yesterday and holds only days up to it. Periods without transactions appear with zeros.

### `GET /charts/categories?days=30&direction=out`

`days`: whole number from 7 to 365, default 30. `direction`: `out` or `in`, default `out`. Response: `state`, `currency`, `direction`, `days`, `items` (each `category`, `total_kobo` as a positive magnitude, `share_bps`). At most six categories are listed; the rest are rolled into one `other` item. `share_bps` is in basis points and the shares sum to exactly 10000.

### `GET /charts/forecast?horizon_days=30`

`horizon_days`: exactly `7`, `14`, `30` or `90`, default 30. Reads the latest stored run for that horizon; it does not compute one. Response: `state` (`ok` or `no_forecast`), `currency`, `experimental` (always `true`), `as_of`, `horizon_days`, `stale_days` (how far the run lags a run made now), `reserve_kobo`, `first_breach_day` (null when the band never drops below the reserve), `actual` (the last 30 days of realized balance, each `day` and `balance_kobo`) and `forecast` (each `day`, `lower_kobo`, `median_kobo`, `upper_kobo`; a point never lacks one of the three). With `no_forecast` both arrays are empty.

### `GET /charts/forecast-accuracy`

No parameters. Backtests the baseline and three trivial benchmarks on the business's own history. Response: `state` (`ok`, `empty` or `insufficient_history`), `currency`, `experimental` (always `true`), `origins`, `models` (each `model`, `has_band`, `overall_cum_mae_kobo`, `horizons` with `horizon`, `cum_mae_kobo`, `coverage_bps`), `baseline_beats_zero` (decided by the server so apps never compare scores) and `note`. `coverage_bps` is 0 for a model with no band; read `has_band` first.

`note` is always this fixed text:

> These scores come from this business's own past data. They are experimental and are not a promise about what will happen next.

## Operating reserve

`PATCH /api/v1/businesses/{business_id}` accepts `operating_reserve_kobo` beside or instead of `name` (a field left out is not changed). Whole kobo from 0 to 10000000000000; otherwise 422 `unprocessable`. An empty body is a 400. Owners and admins only; others get 403 with an audited denial (a body that fails validation is rejected with 400 or 422 before the role check, so that case writes no denial row). The reserve is the threshold the `low_balance` rule compares the forecast band against, and `reserve_kobo` on the forecast chart and on alerts is its value at the time.

## Demo business

### `POST /api/v1/demo/business`

Creates, once per user, a deterministic demo business with generated transactions, a stored forecast run and the resulting alert evaluation, so every chart and the alert list can be explored without bank data. The body must be empty (any body is a 400).

| Status | Meaning |
|---|---|
| 201 | A new demo business was built and returned. |
| 200 | The caller already has one; the same business is returned and nothing new is built. |
| 400 | `invalid_request`: a body was sent. |
| 409 | The demo business exists but the caller no longer has access to it. |
| 422 | The caller is at the cap of 10 businesses. |
| 429 | More than 3 requests a minute by one user (a burst of 3, then one every 20 seconds), `Retry-After` is set. |

The response is the business (including `id`, `name`, `currency` and `operating_reserve_kobo`) plus `is_demo: true`. The demo data is generated, not real, and the demo forecast is as experimental as any other.
