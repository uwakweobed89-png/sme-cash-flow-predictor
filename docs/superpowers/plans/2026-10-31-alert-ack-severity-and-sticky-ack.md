# Plan: acknowledge with expected severity, and sticky acknowledgement

Status: DRAFT for owner review, 2026-10-31. Nothing built. Branch to create on go-ahead: `m5b-alert-ack`.
Closes the two open owner decisions in TODO.md ("From the M5 alerts re-review").

## Problem

1. A user acknowledges a warning on screen, the alert escalates to critical, and the tap acknowledges a critical they never saw.
2. Today `upsertActive` (internal/alerts/service.go) reopens an acknowledged alert on every warning to critical flip, and clears `acknowledged_by`. A balance hovering near a threshold re-alerts the user repeatedly.

## Decisions (recommended, owner to confirm)

- D1. `POST /alerts/{alert_id}/ack` requires a JSON body `{"expected_severity": "warning" | "critical"}`. If the alert is open and its current severity differs, answer 409 and change nothing.
- D2. Compare severity, not `updated_at`: every repeat evaluation refreshes `updated_at`, which would cause spurious 409s.
- D3. The severity check applies only to the open to acknowledged transition. Acknowledging an already acknowledged alert stays idempotent: it returns the alert as is, first acknowledger kept, whatever `expected_severity` says. A resolved alert is still 409 `conflict` as today.
- D4. Store `acknowledged_severity` when acknowledging. A refresh reopens an acknowledged alert only if the new severity is strictly above `acknowledged_severity` (warning < critical). Acknowledge at critical and it stays acknowledged through any warning/critical flapping until the alert resolves.
- D5. The field is required, not optional. No client exists yet, so the break is free now and cannot be skipped later.
- D6. Out of scope: flapping across the resolve boundary (balance bouncing over the reserve), which opens a fresh alert each time. Wait for real data before designing for it.

## Access control matrix

No change. `AcknowledgeAlert` keeps its current roles (see docs/API_ALERTS_CHARTS.md). The new body field is validated, not trusted, and grants nothing.

## Files

- Create: `migrations/00008_alert_ack_severity.sql`
- Modify: `internal/alerts/service.go` (reopen rule, `Alert` struct field), `internal/alerts/queries.go` (Acknowledge signature, 409 error, `alertColumns`, `scanAlert`), `internal/alerts/handlers.go` (decode body, map the 409)
- Modify tests: `internal/alerts/service_test.go`, `internal/alerts/handlers_test.go`, `internal/alerts/refresh_test.go`, `internal/server/alerts_integration_test.go`, `internal/server/m5_empty_business_test.go` (the ack route entry has an empty body today)
- Modify: `scripts/neon-check.sh` (line 116 sends `{}`), `docs/API_ALERTS_CHARTS.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `TODO.md`, `docs/SECURITY_LOG.md` if the review finds anything

## Tasks (test first, one commit each)

1. **Migration 00008.** Add nullable `acknowledged_severity text CHECK (IN ('warning','critical'))`. Backfill `acknowledged_severity = severity` for rows with status `acknowledged`. Then add `CHECK (status <> 'acknowledged' OR acknowledged_severity IS NOT NULL)`. Down migration drops the check and the column. The Neon database holds acknowledged demo alerts from the 2026-10-30 walk, so the backfill matters there.
2. **Acknowledge takes the expected severity.** Failing tests first: matching severity acknowledges and stores `acknowledged_severity`; mismatch on an open alert returns the new `ErrSeverityChanged` and changes nothing (row and audit unchanged); already acknowledged is idempotent with any value; resolved is `ErrResolved`; unknown or foreign alert id is still the same 404.
3. **Handler.** Decode with `httpx.DecodeJSON` (strict, rejects unknown fields). Missing or invalid `expected_severity` is 400 `invalid_request`. 409 uses `httpx.WriteErrorDetails` with code `severity_changed` and the current alert in `details`, so the client re-renders and asks again. Test the three outcomes over HTTP.
4. **Sticky reopen rule.** Failing tests first, in `refresh_test.go`: acknowledge at critical, flip to warning, flip to critical: stays acknowledged. Acknowledge at warning, flip to critical: reopens and clears `acknowledged_by`, `acknowledged_at`, `acknowledged_severity`. Replace the `escalated` computation with "was acknowledged and new rank > acknowledged rank", keep the `escalate_alert` audit action for non-acknowledged escalations.
5. **Callers and docs.** Update the sweep test entry, the Neon script, API docs (new body, 400 and 409 shapes, new response field), CHANGELOG.
6. **Verify.** `go vet`, `go build`, `go test -count=1 -p 2 ./...` with Docker Desktop running. Mutation-check: drop the severity comparison (task 2), drop the rank comparison (task 4), drop the backfill (migration test against a row inserted before 00008).
7. **Reviewer pass.** Sonnet reviewer (not Opus, per owner rule) on the branch; log findings in docs/SECURITY_LOG.md; fix test-first.
8. **Owner Neon check.** Run `scripts/neon-check.sh` after the change. This is the first run of migration 00008, and it covers a backfilled acknowledged row. Merge and push only on the owner's go-ahead.

## Risks

- Breaking API change on one route. No client exists; the only caller in the repo is the Neon script.
- Migration touches existing rows (backfill). The check constraint is added only after the backfill; if the order is wrong the migration fails on Neon, so test it against a database that already holds an acknowledged row.
- Deploy ordering: Render runs migrations at boot on the direct URL, so 00008 applies when the new image starts. The old image would break on the new check constraint only if it acknowledged a row, which it cannot do once new code is live. Deploy as one step.
- The reopen rule reads `acknowledged_severity` under the existing business row lock, so no new concurrency path. The concurrency tests already listed in TODO.md (evaluator versus ack) remain open and are not part of this change.

## Not verified yet

Whether the 409 `details` payload fits the existing client error envelope: `WriteErrorDetails` exists and is tested, but I have not read how other routes use it.

## Estimate

About half a day of focused work, mostly the tests. If it runs past a day, ship D1 to D3 first (the severity check) and defer D4.
