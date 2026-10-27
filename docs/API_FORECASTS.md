# Forecast API

Both routes live under `/api/v1/businesses/{business_id}` and need a Supabase bearer token. Amounts are integer kobo.

## `POST /forecasts`

Body: `{"horizon_days": 7 | 14 | 30 | 90}`. Unknown fields and any other horizon are rejected with 400.

Computes a forecast from the business's ledger as of yesterday (UTC) and stores it as an immutable run.

| Status | Meaning |
|---|---|
| 201 | A new run was stored. |
| 200 | The data, model and settings are unchanged, so the existing run is returned and nothing is written. |
| 400 | `invalid_request`: bad body or horizon. |
| 403 | The caller is a viewer. The denial is audited. |
| 404 | Unknown business or not a member (the same response for both). |
| 409 | The business holds its maximum of 500 stored runs. Runs older than 30 days that a newer run supersedes are pruned first, so this is a backstop. |
| 422 | Not enough recent activity: at least 8 weeks of data, with transactions on at least 20 days of the last 56 and the latest within 14 days. |
| 429 | More than 10 runs a minute by one user (`Retry-After` is set), or 16 new runs stored for the business in 24 hours (`Retry-After` is the seconds until the oldest of those runs leaves the 24 hour window). |

A 200 can return an older run than `GET /forecasts/latest`. Runs are keyed on the ledger content, model and settings, not on `as_of`, so if the ledger returns to a state that was forecast before (for example a deleted transaction is restored), the earlier run is returned. `as_of` on the response says which day it was computed for.

## `GET /forecasts/latest?horizon_days=30`

Returns the newest run for that horizon (404 if none exists), including `stale_days`: how many days its `as_of` lags behind the `as_of` a run made now would use. `horizon_days` is required, appears once, and must be exactly `7`, `14`, `30` or `90` (no sign, no leading zeros).

## Roles

| Role | POST | GET |
|---|---|---|
| owner, admin, accountant | yes | yes |
| viewer | no | yes |
| not a member | 404 | 404 |

## Response

`id`, `business_id`, `model`, `model_params`, `as_of`, `horizon_days`, `history_days`, `input_hash`, `opening_balance_kobo`, `created_at`, `stale_days`, `experimental`, and `points`. Each point has `day`, `net_kobo` and the balance band `balance_lower_kobo`, `balance_median_kobo`, `balance_upper_kobo` (nominally an 80 percent band: coverage was measured only on invented data and is off, see `forecast-backtest.md`). `stale_days` is 0 on a `POST`, which always computes as of the newest day; it is meaningful on `GET`.

**`experimental` is always `true`.** The baseline does not beat predicting zero on the invented backtest data (see `forecast-backtest.md`) and has never seen real data, so clients must not present it as a trusted forecast.
