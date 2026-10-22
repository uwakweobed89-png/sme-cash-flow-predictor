# M3: Jobs and Provider Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A business links a provider connection, a verified webhook (or a manual sync) enqueues a `sync_provider` job, and an in-process worker pulls the provider's transactions into the ledger exactly once, surviving a worker that dies mid-job.

**Architecture:** `jobs` owns the Postgres queue (claim with `FOR UPDATE SKIP LOCKED`, lease, heartbeat, reaper, backoff with jitter, dead state) and the worker loop. `provider` defines the `Provider` interface and a labelled **fake** implementation; the Mono adapter is a later, separate task that implements the same interface. `providersync` holds the `sync_provider` handler and writes through a new `ledger` method so dedupe, row caps and audit stay in one place. A public `POST /webhooks/{provider}` route verifies an HMAC over the raw body and only enqueues; it never touches the ledger.

**Tech Stack:** Go 1.27, chi, pgx v5, goose, google/uuid, `crypto/hmac` and `crypto/sha256`, testcontainers-go (tests). No new third-party dependencies.

**Spec:** `docs/MASTER_ARCHITECTURE.md` sections 5 (job flow), 10 (job contract, idempotency keys), 11 (webhook route). Roadmap: `docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md` (M3, Review Focus 2 and 5). Depends on M2 (merged; master head `97dc456` when this plan was written).

## Global Constraints

- The Mono account is not available (needs a work email). Every provider payload in this milestone is **fake** and says so in code, test names and docs. Nothing here claims Mono compatibility; the Mono webhook scheme and API shape are unverified until the owner has an account.
- Job truth lives in Postgres only. No Redis.
- Job states are exactly `queued | running | done | failed | dead` (spec section 10). `dead` rows are never deleted.
- Backoff always has jitter. Every job has a timeout. Every failure writes `last_error`.
- `last_error` and logs never contain a webhook secret, signature, provider token or DSN.
- Idempotency key for `sync_provider` is `sha256(connection_id + ":" + window_start + ":" + window_end)` with RFC 3339 UTC timestamps, hex encoded. A duplicate key makes enqueue a no-op that returns the existing job id.
- Webhook route: unauthenticated by design, so the signature is the only gate. Constant-time compare, raw body, 64 KiB body cap, IP rate limit, 5 minute timestamp window. Bad signature, stale timestamp and malformed body return the same 401 envelope. A valid signature for an unknown connection returns the same 202 as a known one (no existence oracle).
- Money is `int64` kobo. Provider rows reuse the M2 row caps (200,000 per business, 500,000 per user including deleted businesses) and the account `FOR UPDATE` lock and balance range check.
- A cap or validation failure inside a sync is **non-retryable**: the job goes straight to `dead` with `last_error`.
- The fake provider is registered only when `APP_ENV` is `development` or `staging` and `FAKE_PROVIDER_WEBHOOK_SECRET` is non-empty. `config.Load` defaults an unset `APP_ENV` to `development`, so deploys must set it explicitly; Task 8 tests all three cases.
- Work on a branch `m3-jobs-sync` from master. Before merge, a separate reviewer agent (model `sonnet`, owner rule: no Opus subagents) runs a hostile review and security pass; confirmed findings go to `docs/SECURITY_LOG.md`.
- Types and third-party calls are uncompiled until run; check any library API with `go doc`. DB tests need Docker Desktop running.

## Access control matrix (new action)

| Action | owner | admin | other roles |
|---|---|---|---|
| `connect_provider` (create a connection, trigger a manual sync) | allow | allow | deny (403 plus denied audit row) |

Strangers get the uniform 404. Reading a connection needs membership only (any role). The webhook route has no role: it enqueues work for a connection id the signature already vouched for.

## Owner decisions

1. **Credential storage:** the fake provider holds no credentials, so nothing is encrypted in M3. The Mono adapter plan must decide encryption at rest (recommended: AES-256-GCM with an env-held key) before any token is stored.
2. **Render free tier sleeps:** the in-process worker only runs while the API is awake; a webhook wakes it and the job then runs. Accepted for the MVP, revisit when a paid host is chosen.
3. **Fake provider in staging:** allowed outside production. Confirm.

## Review Focus

1. **Worker dies mid-job (Task 3):** lease expires, the job runs again exactly once more, rows are not duplicated.
2. **Same webhook replayed (Task 8):** one job, one set of transactions, same balance.
3. **Stale or future-dated signed webhook (Task 8):** rejected with the uniform 401.
4. **Connection whose account was soft-deleted, or whose business was deleted (Task 7):** job dies with a clear `last_error`, never loops, never writes.
5. **Provider returns more rows than the cap allows (Task 7):** job goes `dead`, no partial insert, the cursor does not advance.
6. **Provider returns an already-seen `external_id` with a different amount (Task 5):** first write wins, no overwrite, counted as a duplicate.
7. **Two workers claim at once (Task 2):** each job is claimed by exactly one.

## File Structure

```text
migrations/00004_jobs_provider.sql        jobs, provider_connections, transactions.source widened
internal/jobs/queue.go                    Queue: Enqueue, Claim, Heartbeat, Complete, Fail, Reap
internal/jobs/backoff.go                  Backoff(attempt, base, max, jitter)
internal/jobs/worker.go                   Worker: handler registry, loop, heartbeat, shutdown
internal/provider/provider.go             Provider interface, Event, Transaction, Page
internal/provider/fake/fake.go            Fake provider (MOCK): signature scheme, fixture pages
internal/provider/registry.go             Registry: Get(name) (Provider, bool)
internal/connections/service.go           provider_connections create/get, authz, audit
internal/connections/handlers.go          POST/GET connection routes, manual sync route
internal/providersync/handler.go          sync_provider job handler
internal/webhook/handler.go               POST /webhooks/{provider}
internal/ledger/provider_rows.go          InsertProviderRows
internal/authz/matrix.go                  add ConnectProvider (modify)
internal/server/server.go                 mount webhook and connection routes (modify)
cmd/api/main.go                           start and stop the worker (modify)
```

---

### Task 1: Migration 00004

**Files:**
- Create: `migrations/00004_jobs_provider.sql`
- Test: `internal/db/migrate_test.go` (extend) or a new `internal/jobs/schema_test.go`

**Interfaces:**
- Produces: tables `jobs` and `provider_connections`; `transactions.source` accepts `'csv'` and `'provider'`.

`jobs` columns exactly as spec section 10, with `status` CHECK in the five states, `attempts int NOT NULL DEFAULT 0`, `max_attempts int NOT NULL`, `idempotency_key text NOT NULL UNIQUE`, `payload jsonb NOT NULL`, `run_at timestamptz NOT NULL DEFAULT now()`. Index `jobs_claim_idx ON jobs (run_at) WHERE status = 'queued'` and `jobs_lease_idx ON jobs (lease_expires_at) WHERE status = 'running'`.

`provider_connections`: `id uuid PK`, `business_id`, `account_id` with `FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id)`, `provider text CHECK (provider ~ '^[a-z][a-z0-9_]{1,31}$')`, `external_ref text NOT NULL CHECK (char_length(external_ref) BETWEEN 1 AND 200)`, `cursor text NOT NULL DEFAULT ''`, `status text CHECK (status IN ('active','disabled'))`, `created_by uuid`, timestamps, `deleted_at`. Unique `(provider, external_ref)` where `deleted_at IS NULL` so one provider account cannot feed two businesses.

- [ ] **Step 1: Write the failing test** `TestMigration00004`: after `db.Migrate`, inserting a `jobs` row with `status = 'bogus'` fails; a second insert with the same `idempotency_key` fails; a `transactions` row with `source = 'provider'` succeeds and `source = 'x'` fails; two active connections with the same `(provider, external_ref)` fail.
- [ ] **Step 2: Run** `go test ./internal/db/ -run TestMigration00004 -count=1`. Expected: FAIL (table does not exist).
- [ ] **Step 3: Write the migration** with `-- +goose Up` and a `-- +goose Down` that drops only the new tables and restores the old CHECK. Replace the CHECK on `transactions.source` by dropping its generated name via `ALTER TABLE ... DROP CONSTRAINT transactions_source_check` then adding the widened one.
- [ ] **Step 4: Run the test.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(db): add jobs and provider connections tables`.

---

### Task 2: Queue

**Files:**
- Create: `internal/jobs/queue.go`, `internal/jobs/backoff.go`
- Test: `internal/jobs/queue_test.go`, `internal/jobs/backoff_test.go`

**Interfaces:**
- Produces:
  - `type Job struct { ID uuid.UUID; Type string; Payload []byte; Attempts, MaxAttempts int }`
  - `type Queue struct{ ... }`, `func NewQueue(pool *pgxpool.Pool) *Queue` with an unexported injectable `now func() time.Time` set by `func (q *Queue) WithClock(now func() time.Time) *Queue`
  - `func (q *Queue) Enqueue(ctx context.Context, tx pgx.Tx, typ string, payload []byte, key string, maxAttempts int) (id uuid.UUID, created bool, err error)` (runs on the caller's tx so a webhook can enqueue atomically; duplicate key returns the existing id and `created == false`)
  - `func (q *Queue) Claim(ctx context.Context, workerID string, lease time.Duration) (*Job, error)` (nil, nil when empty)
  - `func (q *Queue) Heartbeat(ctx context.Context, id uuid.UUID, workerID string, lease time.Duration) error` (error `ErrLeaseLost` when `locked_by` no longer matches)
  - `func (q *Queue) Complete(ctx context.Context, id uuid.UUID, workerID string) error`
  - `func (q *Queue) Fail(ctx context.Context, id uuid.UUID, workerID string, cause error, retryable bool) error` (retryable and attempts left: back to `queued` with `run_at = now + Backoff`; otherwise `dead`; always sets `last_error`, truncated to 500 bytes)
  - `func (q *Queue) Reap(ctx context.Context) (requeued, dead int, err error)`
  - `func Backoff(attempt int, base, max time.Duration, jitter func() float64) time.Duration` (exponential `base * 2^(attempt-1)` capped at `max`, then multiplied by `0.5 + jitter()/2` so it lands between 50% and 100% of the cap-limited value; `jitter` returns [0,1))
  - `var ErrLeaseLost = errors.New("job lease lost")`

Claim sets `status = 'running'`, `locked_by`, `locked_at`, `lease_expires_at = now + lease` and increments `attempts` in one `UPDATE ... WHERE id = (SELECT id FROM jobs WHERE status = 'queued' AND run_at <= now ORDER BY run_at, created_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING ...`. The attempt counts at claim time, so a crashed run is already counted when the reaper sees it. Reap moves expired `running` jobs to `queued` (immediate `run_at`) when `attempts < max_attempts`, else `dead` with `last_error = 'lease expired'`.

- [ ] **Step 1: Write the failing tests**
  - `TestEnqueueIsIdempotentOnKey`: two enqueues, same key, returns the same id and `created` true then false; one row.
  - `TestClaimIsExclusive`: enqueue 20 jobs, 8 goroutines claim until nil; every id claimed exactly once.
  - `TestFailRetriesWithBackoffThenDies`: `max_attempts = 2`; claim, `Fail(retryable)` leaves `queued` with `run_at` in the future and `last_error` set; second claim after moving the clock, `Fail` again leaves `dead`.
  - `TestNonRetryableFailGoesStraightToDead`.
  - `TestReapRequeuesExpiredLeaseAndKillsExhausted`: two running jobs with past leases, one with `attempts = max_attempts`; Reap returns `(1, 1)`.
  - `TestHeartbeatAfterReapIsLeaseLost`: claim, expire, reap, reclaim by worker B, then `Heartbeat` and `Complete` by worker A both return `ErrLeaseLost` (a stale worker cannot finish a job it lost).
  - `TestBackoffBounds`: for attempts 1 to 10 and jitter 0, 0.5 and 0.999, the result is within `[0.5*cap, cap]` where `cap = min(base*2^(n-1), max)`, and never above `max`.
- [ ] **Step 2: Run** `go test ./internal/jobs/ -count=1`. Expected: FAIL (package missing).
- [ ] **Step 3: Implement** the signatures above. `Complete` and `Fail` include `AND locked_by = $worker AND status = 'running'` and return `ErrLeaseLost` on zero rows.
- [ ] **Step 4: Run the tests.** Expected: PASS, including `-count=5` for the claim test.
- [ ] **Step 5: Commit** `feat(jobs): add postgres queue with lease and reaper`.

---

### Task 3: Worker

**Files:**
- Create: `internal/jobs/worker.go`
- Test: `internal/jobs/worker_test.go`

**Interfaces:**
- Consumes: `Queue` from Task 2.
- Produces:
  - `type Handler func(ctx context.Context, job Job) error`
  - `type Retryable interface{ error; Retryable() bool }` and `func Permanent(err error) error` (wraps an error so the worker treats it as non-retryable)
  - `type Spec struct { Handler Handler; Timeout time.Duration; MaxAttempts int; BackoffBase, BackoffMax time.Duration }`
  - `type Worker struct{ ... }`, `func NewWorker(q *Queue, specs map[string]Spec, logger *slog.Logger) *Worker`, `func (w *Worker) Run(ctx context.Context) error` (returns when `ctx` is done and the in-flight job has finished or been abandoned)
  - Tunables with defaults, settable for tests: poll interval 2s, lease 30s, heartbeat every lease/3, reap every 15s.

Behaviour: each loop claims one job; runs its handler under `context.WithTimeout(spec.Timeout)` while a goroutine heartbeats; a panic is recovered and treated as a retryable failure; an unknown job type is a permanent failure (`last_error = 'unknown job type'`). If `Heartbeat` returns `ErrLeaseLost`, the handler's context is cancelled and the worker does not call `Complete` or `Fail`. On shutdown the in-flight job is given its remaining timeout, then abandoned (lease expiry will requeue it).

- [ ] **Step 1: Write the failing tests**
  - `TestWorkerRunsHandlerAndCompletes`.
  - `TestKillTheWorkerMidJob` (Review Focus 1): handler for worker A blocks on a channel after incrementing a counter; cancel A's context; force `lease_expires_at` into the past with SQL; start worker B with a handler that increments the counter and returns nil; assert the job ends `done`, `attempts == 2`, and the handler ran to completion exactly once (A's was abandoned, B's finished).
  - `TestStaleWorkerCannotCompleteAfterLosingLease`: A's handler returns nil after B has reclaimed; the row is still owned by B and `done` only after B finishes.
  - `TestPanicIsRetriedThenDead`, `TestPermanentErrorIsDeadImmediately`, `TestHandlerTimeoutFailsRetryably`, `TestUnknownTypeDies`.
- [ ] **Step 2: Run** `go test ./internal/jobs/ -run Worker -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** as above. Use small durations (lease 300ms, poll 20ms) through the test-only setters.
- [ ] **Step 4: Run.** Expected: PASS; run `-race` once (`go test -race ./internal/jobs/`), noting that `-race` needs cgo and may be unavailable on this machine; report if it is.
- [ ] **Step 5: Commit** `feat(jobs): add worker with heartbeat and shutdown`.

---

### Task 4: Provider interface and fake provider

**Files:**
- Create: `internal/provider/provider.go`, `internal/provider/registry.go`, `internal/provider/fake/fake.go`
- Test: `internal/provider/fake/fake_test.go`

**Interfaces:**
- Produces:
  - `type Transaction struct { ExternalID string; PostedOn time.Time; AmountKobo int64; Narration string }`
  - `type Page struct { Transactions []Transaction; NextCursor string }` (empty `NextCursor` means the last page)
  - `type Event struct { ConnectionID uuid.UUID; WindowStart, WindowEnd time.Time; Timestamp time.Time }`
  - `type Provider interface { Name() string; VerifyWebhook(h http.Header, body []byte, now time.Time) (Event, error); Fetch(ctx context.Context, externalRef, cursor string) (Page, error) }`
  - `var ErrBadSignature = errors.New("webhook rejected")` (one error for every rejection reason so callers cannot leak which check failed)
  - `type Registry struct{}`, `func NewRegistry(ps ...Provider) *Registry`, `func (r *Registry) Get(name string) (Provider, bool)`
  - `package fake`: `func New(secret []byte, fixtures map[string][]provider.Page) *Fake`; `func Sign(secret, body []byte) string` (hex HMAC-SHA256); header name `X-Fake-Signature`; body is JSON `{"connection_id": "<uuid>", "window_start": "<RFC3339>", "window_end": "<RFC3339>", "timestamp": "<RFC3339>"}`. `Fake.Name()` returns `"fake"`. Fixtures are keyed by `externalRef`; `Fetch` returns the page for the cursor (`""` is the first page, a page's `NextCursor` is the key of the next).

`VerifyWebhook` order: header present, secret non-empty, body at most 64 KiB, `hmac.Equal` on decoded hex, strict JSON decode with unknown fields rejected, `connection_id` a UUID, `|now - timestamp| <= 5 minutes`. Every failure returns `ErrBadSignature`. The package doc comment states it is a MOCK for tests and demos and implements no real provider's scheme.

- [ ] **Step 1: Write the failing tests** for `VerifyWebhook`: valid; wrong secret; empty secret never verifies even a signature made with an empty key; tampered body; missing header; non-hex header; timestamp 6 minutes old; timestamp 6 minutes ahead; unknown JSON field; non-UUID connection id; 64 KiB + 1 body. All failures `errors.Is(err, provider.ErrBadSignature)`. `Fetch` returns pages in order and an unknown `externalRef` returns an error.
- [ ] **Step 2: Run** `go test ./internal/provider/... -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(provider): add provider interface and fake provider`.

---

### Task 5: Ledger insert for provider rows

**Files:**
- Create: `internal/ledger/provider_rows.go`
- Test: `internal/ledger/provider_rows_test.go`

**Interfaces:**
- Consumes: `Service.limits`, `insertTransactionsSQL` pattern, `accountBalance`, `Categorize` (all in package `ledger`).
- Produces:
  - `type ProviderRow struct { ExternalID string; PostedOn time.Time; AmountKobo int64; Narration string }`
  - `func (s *Service) InsertProviderRows(ctx context.Context, tx pgx.Tx, businessID, accountID uuid.UUID, rows []ProviderRow) (inserted, duplicate int, err error)`

Runs inside the caller's transaction (the sync handler also advances the cursor there). It locks the account `FOR UPDATE`, requires it live and in the business, validates each row with the same limits as CSV (non-zero amount within +/- 10,000,000,000,000 kobo, date on or after 2000-01-01 and not after tomorrow, narration cleaned and at most 500 runes, external id 1 to 200 bytes), enforces the per-business and per-user caps with the same counts and the same creator advisory lock as `importHoldingSlot`, inserts with `source = 'provider'` and `ON CONFLICT (account_id, source, external_id) DO NOTHING`, and range-checks the resulting balance. Returns `ErrTransactionLimit` (existing sentinel) when a cap would be passed, and a new `ErrInvalidProviderRow` (exported, carries the index, no row text) on a bad row. Nothing is inserted on any error.

- [ ] **Step 1: Write the failing tests**: inserts and categorizes; second call with the same rows inserts 0 and leaves the balance unchanged; same `ExternalID` with a different amount keeps the first (Review Focus 6); per-business cap and per-user cap (reuse `WithLimits`) refuse the whole batch with nothing stored; soft-deleted account returns not found; account of another business returns not found; zero amount, out-of-range amount and a 501-rune narration each return `ErrInvalidProviderRow`; two concurrent calls that together overflow the balance: exactly one succeeds (mirror `TestConcurrentImportsCannotOverflow`).
- [ ] **Step 2: Run** `go test ./internal/ledger/ -run ProviderRows -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Factor the shared cap-check query out of `importHoldingSlot` into an unexported helper rather than copying it; the existing ledger tests must still pass.
- [ ] **Step 4: Run** the whole `./internal/ledger/` package. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ledger): insert provider rows with caps and dedupe`.

---

### Task 6: Connections service and routes

**Files:**
- Create: `internal/connections/service.go`, `internal/connections/handlers.go`
- Modify: `internal/authz/matrix.go` (add `ConnectProvider` and its owner/admin rule), `internal/server/server.go` (mount routes)
- Test: `internal/connections/service_test.go`, `internal/server/connections_integration_test.go`

**Interfaces:**
- Consumes: `authz.Require`, the business router's variadic `mounts`, `queue.Enqueue`.
- Produces:
  - `type Connection struct { ID, BusinessID, AccountID uuid.UUID; Provider, ExternalRef, Status string; CreatedAt time.Time }`
  - `type Service`, `func NewService(pool *pgxpool.Pool, queue *jobs.Queue, registry *provider.Registry) *Service`
  - `func (s *Service) Create(ctx context.Context, c Caller, businessID, accountID uuid.UUID, providerName, externalRef string) (Connection, error)`; `func (s *Service) List(ctx context.Context, businessID uuid.UUID) ([]Connection, error)`; `func (s *Service) SyncNow(ctx context.Context, c Caller, businessID, connectionID uuid.UUID) (jobID uuid.UUID, err error)`
  - `func Routes(svc *Service, ...) func(chi.Router)` mounted at `/businesses/{business_id}/connections` : `POST /`, `GET /`, `POST /{connection_id}/sync`
  - `func SyncPayload(connectionID uuid.UUID, windowStart, windowEnd time.Time) (payload []byte, key string)` (the one place the idempotency key is computed; the webhook handler uses it too)

`Create` re-checks the role in the transaction, requires a live account in that business, requires the provider name to exist in the registry (else 422), maps the unique-violation on `(provider, external_ref)` to 409, and writes an audit row. `SyncNow` uses a window of `[today 00:00 UTC, tomorrow 00:00 UTC)` so repeated clicks on the same day dedupe to one job. Wrong business for a `connection_id` returns the uniform 404.

- [ ] **Step 1: Write the failing tests**: owner creates a connection (201) and an audit row exists; viewer gets 403 plus a denied audit row; stranger gets 404 on every route; account from another business returns 404; unknown provider 422; same `external_ref` twice 409; `SyncNow` twice on one day returns the same job id; a `connection_id` from another business returns 404 and enqueues nothing; the route-coverage walk test (`chi.Walk`) still passes with the three new routes under authn.
- [ ] **Step 2: Run** `go test ./internal/connections/ ./internal/server/ -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Update the matrix test's expected action count in `internal/authz/matrix_test.go` to match the table in this plan.
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(connections): add provider connections and manual sync`.

---

### Task 7: sync_provider handler

**Files:**
- Create: `internal/providersync/handler.go`
- Test: `internal/providersync/handler_test.go`

**Interfaces:**
- Consumes: `provider.Registry`, `ledger.Service.InsertProviderRows`, `jobs.Permanent`, `connections.SyncPayload`.
- Produces: `const JobType = "sync_provider"`, `var Spec = jobs.Spec{Timeout: 5 * time.Minute, MaxAttempts: 5, BackoffBase: time.Minute, BackoffMax: 6 * time.Hour}`, `func NewHandler(pool *pgxpool.Pool, reg *provider.Registry, led *ledger.Service) jobs.Handler`.

The handler decodes the payload strictly, loads the connection (live, `status = 'active'`, business and account live) and `FOR UPDATE`s it. A missing or disabled connection, or a missing account, returns `jobs.Permanent` (Review Focus 4). It fetches pages from the stored `cursor`, collects at most 20 pages (a safety bound, then `Permanent` if the provider keeps returning a next cursor), and in **one transaction** calls `InsertProviderRows` for all rows then writes the new cursor and an audit row (`sync_provider`, counts only). A provider error is retryable and `last_error` carries only the error class, never response bodies. `ErrTransactionLimit` and `ErrInvalidProviderRow` are `Permanent` and leave the cursor unchanged (Review Focus 5).

- [ ] **Step 1: Write the failing tests** with the fake provider: first run inserts all fixture rows and stores the final cursor; running the same payload again inserts 0 (balance unchanged); a run interrupted by a provider error on page 2 inserts nothing and leaves the cursor at `""`, then succeeds on retry; connection soft-deleted, disabled, or whose account is soft-deleted all produce a `Permanent` failure and no rows; a fixture batch over the cap returns `Permanent`, stores nothing and does not advance the cursor; a provider that never ends pagination stops at 20 pages with `Permanent`; the audit row holds counts and no narration text.
- [ ] **Step 2: Run** `go test ./internal/providersync/ -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(sync): add sync_provider job handler`.

---

### Task 8: Webhook route and wiring

**Files:**
- Create: `internal/webhook/handler.go`
- Modify: `internal/server/server.go`, `internal/config/config.go`, `cmd/api/main.go`
- Test: `internal/webhook/handler_test.go`, `internal/server/webhook_integration_test.go`, `internal/config/config_test.go`

**Interfaces:**
- Consumes: `provider.Registry`, `jobs.Queue.Enqueue`, `connections.SyncPayload`.
- Produces:
  - `func Handler(reg *provider.Registry, queue *jobs.Queue, pool *pgxpool.Pool, logger *slog.Logger) http.Handler` serving `POST /webhooks/{provider}`
  - `config.Config.FakeProviderSecret string` read from `FAKE_PROVIDER_WEBHOOK_SECRET` (no default, never logged: add it to the redacted config printer test)
  - `server.Deps` gains `Webhooks http.Handler` (nil means the route is not mounted)
  - `cmd/api/main.go`: builds the registry (fake only when `cfg.Env != "production"` and the secret is non-empty), creates the `Queue` and `Worker` with `providersync.Spec`, runs the worker in a goroutine tied to the root context, and on shutdown waits for it after `srv.Shutdown`.

Behaviour: read at most 64 KiB plus one byte via `http.MaxBytesReader`; unknown provider name returns 404; any `VerifyWebhook` error returns the same 401 envelope; a verified event looks up the connection by id and provider **only to decide whether to enqueue**, and enqueues in one short transaction with `SyncPayload`; known, unknown and duplicate all return the same `202 {"data":{"status":"accepted"}}`. The route sits under an IP rate limiter (`ratelimit.Middleware` with `ipKey`, 60 per minute burst 60) that charges every request, since there is no user to key on.

- [ ] **Step 1: Write the failing tests**
  - `TestBadSignatureStaleAndMalformedAreIdenticalResponses`: compare status and body (minus `request_id`) for wrong signature, stale timestamp, malformed JSON.
  - `TestUnknownConnectionLooksLikeKnown` (same 202 body, but no job row for the unknown one).
  - `TestDuplicateWebhookEnqueuesOneJobAndOneSetOfTransactions` (Review Focus 2): send the same signed body three times, run a worker, assert one `jobs` row, transaction count equal to the fixture rows, balance unchanged by the second and third.
  - `TestWebhookBodyOverLimitIs413Or401` (pick the 401 envelope for uniformity; the test pins whichever the code returns and asserts no job).
  - `TestWebhookIsRateLimitedByIP` (61st request in the burst gets 429).
  - `TestFakeProviderNotRegisteredInProduction` and `TestFakeProviderNotRegisteredWithoutSecret` in `cmd/api`.
  - `TestAuthenticatedRoutesStillRejectWebhookCredentials`: the webhook route is outside `/api/v1`, and a webhook-signed request to `/api/v1/me` gets 401.
- [ ] **Step 2: Run** `go test ./internal/webhook/ ./internal/server/ ./internal/config/ ./cmd/api/ -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Do not add the webhook route to the `chi.Walk` authn-coverage test's `{business_id}` set; add a separate assertion that lists every route outside `/api/v1` and expects exactly `/healthz`, `/readyz` and `/webhooks/{provider}`.
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(webhook): add verified webhook route and start worker`.

---

### Task 9: End-to-end, review and docs

**Files:**
- Test: `internal/server/sync_e2e_test.go`
- Modify: `docs/SECURITY_LOG.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `TODO.md`, `docs/MASTER_ARCHITECTURE.md` (webhook and connection routes, new action count)

- [ ] **Step 1: Write the e2e test** through the real server and worker: create business and account over HTTP, create a fake connection, send a signed webhook, wait (poll up to 10s) for `done`, list transactions over HTTP and compare to the fixtures, replay the webhook, and confirm the balance is unchanged. Add a stranger check on every connection route.
- [ ] **Step 2: Run** `go vet ./... && go build ./... && go test -count=1 -p 2 ./...`. Expected: all packages ok.
- [ ] **Step 3: Reviewer pass.** Spawn the `reviewer` agent with `model: "sonnet"` and the diff `master..m3-jobs-sync`; tell it Docker is running and ask for hostile review plus security pass, with focus on the webhook gate, lease handling, and the ledger caps. Fix confirmed findings test-first and log them in `docs/SECURITY_LOG.md` with the standing-rule question.
- [ ] **Step 4: Update docs.** `PROJECT_STATUS.md` states what was and was not verified (the fake provider is not Mono; Render sleep behaviour and webhook delivery from a real provider are unverified). `TODO.md` gains: Mono adapter and credential encryption, manual replay of dead jobs, `cleanup_expired_state`, and a jobs-per-business enqueue cap.
- [ ] **Step 5: Commit** `docs: record m3 results`, then ask the owner before merging or pushing.

---

## Self-review notes

- **Spec coverage:** jobs table, lease, heartbeat, reaper, `SKIP LOCKED`, jitter backoff, dead state (Tasks 1 to 3); provider interface (4); `sync_provider` with the spec idempotency key (6 to 7); HMAC webhook with replay rejection (4, 8); exit tests: kill-the-worker (3), duplicate webhook (8). Mono sandbox adapter is deliberately out of scope (no account).
- **Type consistency:** `SyncPayload` is defined in Task 6 and used in Tasks 7 and 8; `jobs.Permanent` in Task 3 and used in Task 7; `ProviderRow` in Task 5 maps from `provider.Transaction` in Task 7 (same four fields).
- **Not covered by tests in this plan:** real network behaviour of any provider; multi-instance workers beyond the claim-exclusivity test; Render timeouts.
