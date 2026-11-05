# Calendar history range (plan, for owner review; nothing built on the server)

Goal (owner, 2026-11-05): the Forecast calendar lets someone browse any month and year of a business's real history. A business may be 4 years old or more, so the range comes from the business's own data, not from a number we pick. Transactions arrive from bank statements (CSV import) and bank providers; Gmail tracking is a separate feature with no code today (see the end).

## What exists
- `GET /api/v1/businesses/{id}/charts/cash-position?days=N` returns the daily end-of-day balance for the last N days ending yesterday UTC. N must be 7 to 365 (`internal/charts/cashposition.go`, `handlers.go`). The SQL is already parameterised ($1 business, $2 end, $3 start) and sums every earlier transaction into the opening balance, so a longer window costs more rows returned, not a different query.
- The Flutter calendar (uncommitted) loads `days=365` and so cannot look back further.

## Change (additive, no migration, no new permission)
1. **`first_day` in the response.** The date of the business's earliest live transaction (UTC date), or `null` when there is none. Existing clients ignore it. One small query: `SELECT min(t.posted_on)` over live accounts' transactions for the business.
2. **Optional `from` and `to` query parameters** (`YYYY-MM-DD`), used instead of `days`:
   - `from` and `to` must come together, and not with `days`; otherwise 400 `invalid_request`.
   - `from <= to`, `to <=` yesterday UTC, span at most 366 days, `from` not before 2000-01-01. Anything else is 400 with a fixed message.
   - Implementation: `days = (to - from) + 1` and `end = to`, then the existing `balanceSeries`. The calendar asks for one month (or one year) at a time, so payloads stay small however old the business is.
   - `days=` keeps working exactly as today (7 to 365).
3. **Access control matrix (unchanged, stated for the record).** Same route, same guard as today: members with the existing view permission read it; non-members get the existing 403/404; no new role gets anything. The response only contains the caller's own business, scoped by the `$1` business id from the path.
4. **Abuse limits.** The span cap (366 days) bounds each response; the route sits behind the existing per-user rate limit (to verify in `internal/server` before building; if the chart routes have none, add the same limiter the other chart routes use).
5. **Errors.** Fixed messages only, no SQL or paths, as the other chart handlers.

## Tests (Go, test first; Docker Desktop must be running)
- Handler: `from` without `to`, `to` without `from`, either with `days`, bad date text, `from > to`, `to` in the future, span 367, `from` before 2000, and a valid window each return the right status.
- Service: a business with transactions 4 years back returns `first_day` correctly and a window in that year returns the right balances (including the carried-in opening balance); a business with none returns `first_day: null` and `state: empty`; a window that starts before the first transaction is flat at the opening balance for those days (same rule as today).
- Cross-business: a second business's transactions never appear in the first business's window (ownership check).
- Mutation checks on the span cap and on `to <= yesterday`.
- Update `docs/API_ALERTS_CHARTS.md` (new params, `first_day`).

## Flutter (after the server change)
- Provider keyed by (business, month) calling `from`/`to` for the month on view; cache per month; the first month the picker allows is the month of `first_day`; the last is the month of the forecast end.
- Month and year picker lists every year from `first_day` to the forecast end. A business with no transactions shows only the forecast months.
- Fix the 2 calendar tests that changed, add tests for navigation, the picker bounds, an empty past, a failed month (forecast still shows), and a very old business (4+ years of years in the picker).

## Risks and open points
- A business with years of history makes the opening-balance sum scan more rows. This is the same pattern as today; I would check the query plan on Neon with a few years of generated data before merging, and confirm an index on `transactions(business_id, posted_on)` exists (to verify in `migrations/`).
- Time zones: all dates are UTC days, as the rest of the charts.
- Gmail: nothing in the repo reads email. Tracking transactions from Gmail would be its own feature (Google sign-in permission, parsing emails into transactions, storing and deleting mail-derived data, and showing the user what was read). It touches auth and personal data, so it gets its own plan and your review before any code. This change does not depend on it: whatever the source, the calendar reads the transactions table.
