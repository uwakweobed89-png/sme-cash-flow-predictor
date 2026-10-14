# SME Cash Flow Predictor: Master Architecture

Status: agreed baseline (drafted in a DeepSeek chat, reviewed 2026-10-08). The MVP runs on the reduced free-tier stack in section 14.1. Everything else here is the long-term target and is added only when a real requirement appears.

## Table of Contents

1. Purpose and Guiding Principles
2. Technology Direction
3. System Architecture
4. Request Flow
5. Job Flow
6. Deployment Topology
7. Data Ownership
8. Domain Model (ERD)
9. Authorization Model
10. Job Contract
11. Auth and API Contracts
12. Security Architecture
13. Observability and Reliability
14. MVP Scope vs Later Expansion
15. Engineering Sequence
16. Non-Negotiable Principles
17. Glossary
18. Final Architecture Summary
19. AI Features

---

## 1. Purpose and Guiding Principles

This document defines the production-oriented architecture for a mobile AI-powered SME Cash Flow Predictor. It is written before coding begins so that responsibilities, data ownership, reliability boundaries, security controls, and the MVP-first strategy are decided once and not re-litigated in every pull request.

### Guiding principles

- Architecture first, coding second.
- Prefer simple boundaries that can scale over premature microservices.
- Financial data must have a clear source of truth.
- Forecasting must be measurable and backtested. An LLM must not be the numerical forecasting engine.
- Every external financial integration is treated as unreliable until verified, normalized, deduplicated, and reconciled.
- Facts live in the database. Rules live in code. History lives in the audit log.
- Default deny. Explicit allow.

---

## 2. Technology Direction

```text
Flutter mobile app
Go modular-monolith backend
Python / FastAPI ML service
Supabase Auth + Storage
Neon PostgreSQL (transactional truth)
TimescaleDB (time-series / analytical)
Redis (cache, locks, rate limits, temporary state)
Mono / Plaid / Yodlee / QuickBooks / Xero (provider gateway)
OpenTelemetry + Prometheus + Grafana + Loki + Sentry (observability)
```

---

## 3. System Architecture

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│                              CLIENT LAYER                                    │
│                                                                              │
│   ┌─────────────────────────────┐     ┌──────────────────────────────────┐   │
│   │   Flutter Mobile App        │     │  Secure Token Storage            │   │
│   │   - Dashboard               │────▶│  Keychain (iOS) / Keystore (And) │   │
│   │   - Forecast views          │     │  access + refresh tokens         │   │
│   │   - Scenario simulator      │     └──────────────────────────────────┘   │
│   │   - Alerts / recommendations│                                            │
│   └──────────────┬──────────────┘                                            │
└──────────────────┼───────────────────────────────────────────────────────────┘
                   │
                   │  1. Sign-in / refresh ──────────────▶ Supabase Auth
                   │  2. API calls (JWT in Authorization) ─▶ Load Balancer
                   │
┌──────────────────▼───────────────────────────────────────────────────────────┐
│                         EDGE / ENTRY LAYER                                   │
│                                                                              │
│   ┌──────────────────────────────────────────────────────────────────────┐   │
│   │              Cloud Load Balancer / API Gateway                       │   │
│   │   - TLS termination            - Health checks (/healthz, /readyz)   │   │
│   │   - Rate limiting              - Request routing to Go API replicas  │   │
│   │   - WAF / DDoS protection      - Observability hooks                 │   │
│   └──────────────────────────────┬───────────────────────────────────────┘   │
└──────────────────────────────────┼───────────────────────────────────────────┘
                                   │
┌──────────────────────────────────▼───────────────────────────────────────────┐
│                         IDENTITY & OBJECTS                                   │
│                                                                              │
│   ┌────────────────────────┐          ┌──────────────────────────────────┐   │
│   │   Supabase Auth        │          │   Supabase Storage               │   │
│   │   - Users / sessions   │          │   - Uploaded invoices            │   │
│   │   - JWT issuance       │          │   - Bank statements / CSV        │   │
│   │   - Refresh tokens     │          │   - Generated reports / exports  │   │
│   │   - MFA (later)        │          │   - User-owned documents         │   │
│   └───────────┬────────────┘          └──────────────────────────────────┘   │
└───────────────┼──────────────────────────────────────────────────────────────┘
                │  JWKS (public keys for JWT verification)
                │
┌───────────────▼──────────────────────────────────────────────────────────────┐
│                       APPLICATION LAYER (Go)                                 │
│                                                                              │
│   ┌────────────────────────────────────┐   ┌─────────────────────────────┐   │
│   │   Go API  (cmd/api)                │   │   Go Worker  (cmd/worker)   │   │
│   │   - Modular monolith               │   │   - Same codebase           │   │
│   │   - Business authority             │   │   - Separate deployment     │   │
│   │   - JWT verify + authorization     │   │   - No public HTTP          │   │
│   │   - Domain modules:                │   │   - Executes durable jobs:  │   │
│   │       • Businesses / memberships   │   │       • Provider sync       │   │
│   │       • Accounts / transactions    │   │       • Normalization       │   │
│   │       • Invoices / payments        │   │       • Dedup / reconcile   │   │
│   │       • Forecast orchestration     │   │       • Forecast runs       │   │
│   │       • Scenarios                  │   │       • Alerts              │   │
│   │       • Alerts / recommendations   │   │       • Recommendations     │   │
│   │       • Audit events               │   │   - Retries + backoff       │   │
│   │       • Provider gateway (module)  │   │                             │   │
│   └──────┬─────────┬─────────┬─────────┘   └──────┬─────────┬────────────┘   │
│          │         │         │                     │         │                │
└──────────┼─────────┼─────────┼─────────────────────┼─────────┼────────────────┘
           │         │         │                     │         │
┌──────────▼─────────▼─────────▼─────────────────────▼─────────▼────────────────┐
│                              DATA LAYER                                      │
│                                                                              │
│   ┌────────────────────┐   ┌────────────────────┐   ┌────────────────────┐   │
│   │  PgBouncer /       │   │  PgBouncer /       │   │   Redis            │   │
│   │  Neon Pooler       │   │  Timescale Pooler  │   │   - Cache          │   │
│   └─────────┬──────────┘   └─────────┬──────────┘   │   - Rate limits    │   │
│             │                        │              │   - Temp job state │   │
│   ┌─────────▼──────────┐   ┌─────────▼──────────┐   └────────────────────┘   │
│   │  Neon PostgreSQL   │   │  TimescaleDB       │                            │
│   │  TRANSACTIONAL     │   │  TIME-SERIES /     │                            │
│   │  SOURCE OF TRUTH   │   │  ANALYTICAL        │                            │
│   └────────────────────┘   └────────────────────┘                            │
└──────────────────────────────────────────────────────────────────────────────┘
           │                                            │
┌──────────▼──────────────────┐         ┌───────────────▼──────────────────────┐
│      INTEGRATION LAYER      │         │        INTELLIGENCE LAYER            │
│  Provider Gateway           │         │  Python / FastAPI ML Service         │
│  Mono / Plaid / Yodlee /    │         │  - Feature preparation               │
│  QuickBooks / Xero          │         │  - Forecasting model                 │
│                             │         │  - Confidence intervals              │
│                             │         │  - Model versioning + backtesting    │
└─────────────────────────────┘         └──────────────────────────────────────┘

┌──────────────────────────────────────────────────────────────────────────────┐
│                          OBSERVABILITY LAYER                                 │
│  OpenTelemetry → Prometheus → Grafana                                        │
│  OpenTelemetry → Loki → Grafana                                              │
│  OpenTelemetry → Tracing backend                                             │
│  Sentry → backend errors + mobile crashes + performance                      │
│  PostHog → product analytics (optional)                                      │
└──────────────────────────────────────────────────────────────────────────────┘
```

The Provider Gateway is a module inside the Go modular monolith, not a separate service.

---

## 4. Request Flow

```text
Flutter
  │
  │  1. POST /auth ──────────────────────▶ Supabase Auth
  │                                        returns access + refresh JWT
  │  2. Store tokens in Keychain / Keystore
  │  3. GET /api/v1/businesses/{id}/forecast
  │     Authorization: Bearer <access_token>
  ▼
[Load Balancer]
  TLS terminate, rate limit, health check, route
  ▼
[Go API]
  ├─ 4. Verify JWT signature via Supabase JWKS
  ├─ 5. Extract user_id from claims
  ├─ 6. Load membership from Neon
  ├─ 7. Check authorization matrix
  ├─ 8. Load data from Neon / Timescale
  ├─ 9. Emit OpenTelemetry span + metrics
  └─ 10. Return JSON response
  ▼
Flutter renders dashboard / forecast / alerts
```

Rule: the mobile app never writes business data directly to Supabase tables or Neon. All business writes go through the Go API.

---

## 5. Job Flow

```text
[Provider Webhook]  or  [scheduled tick]
        │
        ▼
[Provider Gateway module]
  - Verify webhook signature + provider identity
  - Idempotency key check
  - Reject replays
        │
        ▼
[Go API internal endpoint] ──enqueue──▶ [jobs table in Neon]
        │
        ▼
[Go Worker]  (polls Neon jobs table, FOR UPDATE SKIP LOCKED)
  ├─ Claim job: status = running, set locked_by + lease_expires_at
  ├─ Heartbeat: extend lease_expires_at while work continues
  ├─ Ingest provider payload
  ├─ Validate + normalize → canonical model
  ├─ Deduplicate + reconcile
  ├─ Persist canonical records to Neon
  ├─ Build immutable forecast input snapshot
  ├─ Call Python/FastAPI ML service (or the in-process baseline in the MVP)
  │       ▼
  │   [ML Service] feature prep → model run → predictions + confidence
  ├─ Store forecast run + points (Neon + Timescale)
  ├─ Evaluate danger-zone rules
  ├─ Generate alerts + recommendations
  ├─ Write audit event
  ├─ On success: job = done
  ├─ On failure: retry with exponential backoff
  └─ After max retries: dead-letter, alert on-call
```

Rule: Redis never owns job truth. Job state lives in Neon.

Rule: a job in `running` whose `lease_expires_at` has passed is presumed abandoned. The reaper returns it to `queued` (counting the attempt) or to `dead` when attempts are exhausted. A crashed worker therefore never strands a job.

---

## 6. Deployment Topology

```text
Environment: dev / staging / prod

[Cloud LB]
  └── Go API replicas        (N = 2–3)
        ├── PgBouncer/Neon Pooler  ──▶ Neon PostgreSQL
        ├── Timescale Pooler       ──▶ TimescaleDB
        ├── Redis client pool      ──▶ Redis
        └── HTTP client pool       ──▶ Providers

[Go Worker replicas]         (N = 1–2, same image)
        ├── PgBouncer/Neon Pooler  ──▶ Neon PostgreSQL
        ├── Redis client pool      ──▶ Redis
        └── HTTP client pool       ──▶ Python ML Service

[Python ML Service]          (N = 1–2, no direct DB writes)

[Supabase Auth + Storage]    (managed)
[Migrations]                 (direct Neon connection, not pooled)
```

Connection budget example:

```text
3 API × 10 pool = 30
2 Workers × 5   = 10
Migrations      =  1
Headroom        = 20
─────────────────────
Total           = 61   (safe under Neon's 100 limit)
```

---

## 7. Data Ownership

| Store | Owns | Never owns |
|---|---|---|
| Supabase Auth | Users, sessions, JWTs, refresh tokens, MFA | Business data |
| Supabase Storage | Invoices, statements, CSV, reports | Structured records |
| Neon PostgreSQL | Businesses, memberships, accounts, transactions, invoices, payments, obligations, provider connections, forecast runs, scenarios, alerts, recommendations, audit events, jobs | Time-series blobs |
| TimescaleDB | Cash positions, forecast series, daily trends, features | Transactional truth |
| Redis | Cache, rate limits, temp state | Any authoritative data |
| Python ML Service | Model versions, feature definitions, metrics | Business state |
| Provider Gateway | Provider credentials, sync cursors, idempotency keys | Business truth |

The one rule: Neon is transactional truth. Timescale is derived and rebuildable. If they disagree, Neon wins.

---

## 8. Domain Model (ERD)

All primary keys are UUIDs.

### Entity list with ownership

| Entity | DB | Purpose |
|---|---|---|
| User | Supabase | Authenticated person |
| Business | Neon | The SME account |
| Membership | Neon | User ↔ Business relationship + role |
| FinancialAccount | Neon | Bank / accounting account |
| ProviderConnection | Neon | Provider credentials + sync state |
| Transaction | Neon | Canonical actual inflow / outflow |
| Invoice | Neon | Expected customer receivable |
| InvoicePayment | Neon | Actual settlement against invoice |
| RecurringCashFlow | Neon | Expected recurring income / expense |
| ForecastRun | Neon | Immutable forecast execution record |
| ForecastPoint | Neon + Timescale | Projected value at a future time |
| Scenario | Neon | Hypothetical change to baseline |
| Alert | Neon | Warning from forecast / risk rules |
| Recommendation | Neon | Proposed action linked to condition |
| AuditEvent | Neon | Security / financial state change |
| Job | Neon | Durable async job state |
| CashPositionSnapshot | Timescale | Historical cash positions |
| DailyFinancialTrend | Timescale | Aggregated metrics per day |
| TimeSeriesFeature | Timescale | Model-ready feature windows |
| ModelPerformanceMetric | Timescale | Backtest error over time |

### ERD

```text
User [S] 1───* Membership [N] *───1 Business [N]
                                      │
                                      ├───* FinancialAccount [N]
                                      │         │
                                      │         └───* Transaction [N]
                                      │
                                      ├───* ProviderConnection [N]
                                      ├───* Invoice [N]
                                      │         │
                                      │         └───* InvoicePayment [N]
                                      │                   │
                                      │                   └───1 Transaction
                                      │
                                      ├───* ForecastRun [N]
                                      │         │
                                      │         └───* ForecastPoint [N+T]
                                      │
                                      ├───* Scenario [N]
                                      ├───* Alert [N]
                                      │         │
                                      │         └───* Recommendation [N]
                                      │
                                      ├───* AuditEvent [N]
                                      └───* Job [N]  (standalone)
```

### Key constraints

| Constraint | Purpose |
|---|---|
| Transaction.provider_txn_id UNIQUE per provider + account | Prevent duplicates |
| Job.idempotency_key UNIQUE | Prevent duplicate execution |
| ForecastRun.input_snapshot_hash | Reproducibility |
| Membership UNIQUE (user_id, business_id) | One membership per pair |
| InvoicePayment must reference real Transaction | Settlement integrity |
| AuditEvent append-only (enforced by DB permissions, no UPDATE or DELETE grant) | Audit integrity |
| Soft deletes on Business, Account, Invoice | Never lose financial history |

---

## 9. Authorization Model

### Roles

```text
owner       : full control, delete business, manage billing
admin       : manage operations, members, integrations; cannot delete business
accountant  : manage financial data; cannot manage members or integrations
viewer      : read-only
```

### Matrix (role × action → allow / deny)

| Action | owner | admin | accountant | viewer |
|---|---|---|---|---|
| view_business | ✅ | ✅ | ✅ | ✅ |
| edit_business_settings | ✅ | ✅ | ❌ | ❌ |
| delete_business | ✅ | ❌ | ❌ | ❌ |
| view_members | ✅ | ✅ | ✅ | ✅ |
| invite_member | ✅ | ✅ | ❌ | ❌ |
| change_member_role | ✅ | ✅ | ❌ | ❌ |
| remove_member | ✅ | ✅ | ❌ | ❌ |
| view_provider_connections | ✅ | ✅ | ✅ | ✅ |
| connect_provider | ✅ | ✅ | ❌ | ❌ |
| disconnect_provider | ✅ | ✅ | ❌ | ❌ |
| trigger_manual_sync | ✅ | ✅ | ✅ | ❌ |
| view_transactions | ✅ | ✅ | ✅ | ✅ |
| view_invoices | ✅ | ✅ | ✅ | ✅ |
| upload_invoice | ✅ | ✅ | ✅ | ❌ |
| edit_invoice | ✅ | ✅ | ✅ | ❌ |
| delete_invoice | ✅ | ✅ | ❌ | ❌ |
| view_forecast | ✅ | ✅ | ✅ | ✅ |
| run_forecast | ✅ | ✅ | ✅ | ❌ |
| view_forecast_history | ✅ | ✅ | ✅ | ✅ |
| view_scenarios | ✅ | ✅ | ✅ | ✅ |
| create_scenario | ✅ | ✅ | ✅ | ❌ |
| delete_scenario | ✅ | ✅ | ❌ | ❌ |
| view_alerts | ✅ | ✅ | ✅ | ✅ |
| acknowledge_alert | ✅ | ✅ | ✅ | ❌ |
| view_recommendations | ✅ | ✅ | ✅ | ✅ |
| view_audit_log | ✅ | ✅ | ❌ | ❌ |
| create_financial_account | ✅ | ✅ | ✅ | ❌ |
| import_transactions | ✅ | ✅ | ✅ | ❌ |

### Invariants (always true, regardless of role)

1. A user can only act on a business they have an active membership in.
2. A user cannot change their own role.
3. A user cannot remove themselves as the last owner.
4. Every state-changing action writes an audit event.
5. The mobile app never decides. It renders what the API returns.
6. Missing (role, action) means deny. Default deny, always.

### M1 implementation decisions (owner-approved 2026-10-09; admin power kept as is)

Member-change invariants beyond the matrix: only an owner may grant, change or remove an owner role; nobody may change their own role; the last owner can never be demoted or removed (enforced under row locks so concurrent attempts cannot leave zero owners).

Admin power: an admin may change the role of, or remove, any non-owner, including other admins, as the matrix allows change_member_role and remove_member for admin. Not restricted further in M1.

### Where the rules live

- Facts in the database: `memberships.role`
- Rules in code: `internal/authz/matrix.go`
- History in the database: `audit_events`

The database stores who you are and what role you have. The code decides what that role can do.

---

## 10. Job Contract

### Job storage

Jobs live in Neon (`jobs` table). Redis, when present, is used only for temporary state.

```sql
jobs
  (PK) id                 uuid
  type                    text
  payload                 jsonb
  status                  text  -- queued | running | done | failed | dead
  attempts                int
  max_attempts            int
  idempotency_key         text UNIQUE
  run_at                  timestamptz
  locked_by               text
  locked_at               timestamptz
  lease_expires_at        timestamptz
  last_error              text
  created_at              timestamptz
  updated_at              timestamptz
  completed_at            timestamptz
```

### Job types (MVP)

| Job | Trigger | Retries | Backoff | Timeout | Writes |
|---|---|---|---|---|---|
| sync_provider | webhook or scheduled | 5 | exp 1m→6h | 5m | Neon transactions, invoices, cursor |
| run_forecast | sync success or manual | 3 | exp 30s→10m | 10m | Neon runs + points, Timescale series |
| evaluate_danger_zone | forecast success | 3 | exp 10s→5m | 30s | Neon alerts, recommendations |
| notify_user | danger zone success | 5 | exp 30s→1h | 30s | Neon audit, external push |
| cleanup_expired_state | daily scheduled | 1 | none | 10m | Neon jobs archive, cache expiry |

### Idempotency keys

```text
sync_provider:        sha256(connection_id + ":" + window_start + ":" + window_end)
run_forecast:         sha256(business_id + ":" + snapshot_hash + ":" + model_version)
evaluate_danger_zone: sha256(forecast_run_id)
notify_user:          sha256(alert_id + ":" + channel)
cleanup_expired:      sha256("cleanup:" + date)
```

Duplicate key means the enqueue is a no-op and returns the existing job id.

### Lifecycle

```text
enqueue → queued ───────────────┐
            │                   │
            │ worker claims     │ run_at future (backoff)
            ▼                   │
          running ───failure────┤
            │  ▲                │
            │  └─ lease expired (reaper requeues, attempt counted)
            │ success           │
            ▼                   │
          done                  │
                                │
          running ───failure───▶│
            │ attempts >= max   │
            ▼                   │
          dead ─────────────────┘  (ops alert, manual replay allowed)
```

### Rules

- Always add jitter to backoff.
- Always timeout jobs.
- Always write `last_error` on failure.
- A running job holds a lease. The worker heartbeats to extend it. The reaper requeues jobs whose lease has expired.
- Dead jobs stay forever (never delete). Replay creates a new row.
- `FOR UPDATE SKIP LOCKED` for multi-worker claim. The lease makes a separate distributed lock unnecessary.

---

## 11. Auth and API Contracts

### Identity flow

```text
Flutter → Supabase Auth → access_token + refresh_token
Flutter stores tokens in Keychain/Keystore
Flutter sends: Authorization: Bearer <access_token>
Go verifies JWT via Supabase JWKS
Go extracts sub → user_id
Go loads membership from Neon → role
Go checks authorization matrix
```

### JWT claims Go trusts

```json
{
  "sub": "user_uuid",
  "aud": "authenticated",
  "exp": 1735689600,
  "iat": 1735686000,
  "iss": "https://<project>.supabase.co/auth/v1",
  "role": "authenticated"
}
```

`sub` is the identity. `role` here is Supabase's role, not the business role. The business role comes from `memberships.role` in Neon.

### Middleware chain order

```text
1.  RequestID     : assign/propagate X-Request-ID
2.  Recover       : catch panics
3.  Logger        : structured request log
4.  Tracer        : OpenTelemetry span
5.  RateLimit     : Redis-backed (in-memory in the MVP)
6.  CORS          : allow mobile origin
7.  Auth          : verify JWT
8.  Authorization : load membership, check matrix
9.  Handler       : business logic
10. Audit         : post-handler audit write
```

### Conventions

```text
Base URL:       https://api.yourapp.com
Versioning:     /api/v1/...
Content-Type:   application/json
Auth header:    Authorization: Bearer <jwt>
IDs:            UUID
Money:          integer minor units + currency (never floats)
Timestamps:     ISO 8601 UTC
```

Money example: `{ "amount": 125000, "currency": "NGN" }`

Each business is locked to a single currency in the MVP, so forecasts never aggregate across currencies.

### Response envelope

Success:

```json
{
  "data": { },
  "meta": { "request_id": "..." }
}
```

Error:

```json
{
  "error": {
    "code": "forbidden",
    "message": "You do not have permission to delete this invoice.",
    "details": { "action": "delete_invoice", "role": "accountant" },
    "request_id": "..."
  }
}
```

### Error codes

```text
400 bad_request
401 unauthorized
403 forbidden
404 not_found
409 conflict
422 unprocessable
429 rate_limited
500 internal_error
503 service_unavailable
```

Rules:

- 404 for resources the user cannot see (no membership). Never 403 there, because it leaks existence.
- 403 only when the caller is a member but their role lacks the action.
- 409 for idempotency collisions.
- 422 for domain validation failures.
- Never return stack traces.

### Endpoint groups (MVP)

```text
Health:        /healthz, /readyz
Me:            GET /api/v1/me
Businesses:    GET, POST, GET{id}, PATCH{id}, DELETE{id}
Members:       GET, POST invite, PATCH role, DELETE
Connections:   GET, POST, DELETE, POST sync
Webhooks:      POST /webhooks/{provider}  (HMAC-verified)
Accounts:      GET, POST                  (create_financial_account)
Imports:       POST /accounts/{id}/imports (raw text/csv body, import_transactions)
Transactions:  GET, GET{id}               (read-only in MVP)
Invoices:      GET, POST, GET{id}, PATCH{id}, DELETE{id}
Forecasts:     GET current, POST run, GET history, GET{id}
Scenarios:     GET, POST, GET{id}, DELETE{id}
Alerts:        GET, POST ack
Recommendations: GET
Audit:         GET
Internal:      POST /internal/jobs/tick, /replay, GET /stats
```

Every route declares its action:

```go
r.With(authz.Require("delete_invoice")).
  Delete("/businesses/{business_id}/invoices/{id}", h.DeleteInvoice)
```

### Pagination

Cursor-based. Never offset.

```http
GET /api/v1/businesses/{business_id}/transactions?limit=50&cursor=eyJpZCI6...
```

Defaults: 25. Max: 100.

### Idempotency

Any POST that creates a resource accepts:

```http
Idempotency-Key: 8f14e45fceea167a5a36dedd4bea2543
```

Same key and same body returns the same response. Same key and a different body returns 409.

### Rate limits

```text
Anonymous:       60 req/min per IP
Authenticated:   600 req/min per user
Write endpoints: 60 req/min per user
Webhooks:        1000 req/min per provider
```

### Audit contract

Every state-changing request writes an audit event, whether allowed or denied.

Implementation note (M1, deviation from a trailing audit middleware): an allowed event is written inside the handler's own database transaction, so it commits or rolls back with the state change. A denied event is written by the authz middleware or the handler failure path outside the rolled-back transaction, with a detached context (`context.WithoutCancel`, 5s bound) so a client disconnect cannot drop it. There is no post-handler audit middleware, because a post-handler write can fail after the state change has already committed. 404, 409 and 400 outcomes write no denied row.

```json
{
  "business_id": "b2f1c6e0-0000-0000-0000-000000000007",
  "user_id": "user_uuid",
  "entity_type": "invoice",
  "entity_id": "inv_01HX...",
  "action": "delete_invoice",
  "result": "allowed",
  "before_state": { "status": "unpaid" },
  "after_state": null,
  "request_id": "req_jkl012",
  "created_at": "2025-01-15T10:32:00Z"
}
```

---

### CSV import contract (M2)

Route: `POST /api/v1/businesses/{business_id}/accounts/{account_id}/imports`, raw body, `Content-Type` one of `text/csv`, `application/csv`, `application/vnd.ms-excel`, `text/plain` (otherwise 415). Returns 201 with `import_id`, `rows_total`, `rows_inserted`, `rows_duplicate`, `balance` and `warnings` (always an array).

- **Dedupe key (v1).** Posting date, signed amount in kobo, narration (lower-cased, whitespace collapsed, control characters removed), the optional reference column (same normalisation), plus an occurrence number among identical rows in the same file, so two genuine identical charges on one day both survive and re-import gives them the same keys. The running balance column is not part of the key. The key is versioned `v1`; changing it later would duplicate history, so a change needs a new version and a migration plan. Limitation: if a bank edits a narration later, the edited row imports as a new row.
- **All or nothing.** Any invalid row rejects the whole file with 422 and nothing is saved (no import row, no transactions, no audit row). Re-import is idempotent, so fix and upload again.
- **Limits.** 5 MiB body (413 above), 10,000 rows, 50 columns, 8 KiB per record, 100 reported row errors (`truncated: true` when more), 4 concurrent imports per process, 16 uploads being read per process (one per user), and 1 running import per business (429 `rate_limited` with `Retry-After: 5` when busy), 20 imports per business per hour (429 with `Retry-After: 600`), 200,000 stored transactions per business (422, nothing saved; a pure duplicate re-import is still allowed at the cap). The per-business guard is per process; across instances the account row lock serialises writers and the hourly and row counts can overshoot slightly, 20 accounts per business, narrations over 500 characters rejected.
- **Dates.** DD/MM/YYYY (also `-` and `.`), YYYY-MM-DD, DD Mon YYYY, each with an optional trailing clock time that is validated and ignored. Two-digit years, time zones and month-first dates are errors. If numeric dates never show a day above 12, the import succeeds with warning `date_order_unconfirmed`.
- **Amounts.** NGN only: optional naira sign, `NGN` or `N`, thousands separators in strict groups of three, at most two decimals. Exponents, other currencies and ambiguous forms are errors. Stored as integer kobo; no floating point.
- **422 shape.** `error.code = "unprocessable"`, `error.details = {"rows": [{"line", "column", "code", "detail"}], "truncated": bool}`. Details carry fixed codes, never row content or driver text.
- **Audit.** One allowed `import_transactions` row per successful import holding ids, file SHA-256, byte size and counts only; never narrations or amounts. Denied attempts are audited once the caller is a member without the role.
- **Future exports.** Any CSV export must neutralise formula cells: prefix a cell starting with `=`, `+`, `-`, `@`, tab or carriage return with a single quote.

## 12. Security Architecture

| Layer | Control |
|---|---|
| Identity | Supabase Auth, secure sessions, account lifecycle |
| Authorization | Go enforces membership + role + matrix |
| Data | Encryption in transit and at rest, least-privilege DB access |
| Integrations | Webhook signature verification, idempotency keys, replay protection |
| Audit | Append-only record of all security/financial state changes |
| Mobile | No provider secrets or privileged credentials in the app |
| Operational | Centralized monitoring, alerting, access review, backups |

Authentication answers "who are you?" (Supabase). Authorization answers "what are you allowed to do for this business?" (Go).

---

## 13. Observability and Reliability

```text
OpenTelemetry → Prometheus → Grafana   (metrics + dashboards)
OpenTelemetry → Loki → Grafana         (logs)
OpenTelemetry → tracing backend        (traces)
Sentry                                  (backend errors + mobile crashes)
PostHog                                 (product analytics, optional)
```

Required metrics:

```text
http_requests_total{route, method, status}
http_request_duration_seconds{route}
jobs_started_total{type}
jobs_completed_total{type, status}
jobs_failed_total{type, reason}
jobs_in_progress{type}
job_duration_seconds{type}
job_queue_depth{type}
jobs_lease_expired_total{type}
db_pool_active{db}
db_pool_waiting{db}
redis_operations_total{op}
provider_sync_failures_total{provider}
```

If you cannot answer "how many forecast jobs are stuck right now?" from Grafana, observability is insufficient.

---

## 14. MVP Scope vs Later Expansion

| MVP | Later |
|---|---|
| Flutter dashboard | Advanced personalization, richer analytics |
| Go modular monolith | Extract services when scaling pressure justifies |
| Supabase Auth + Storage | Enterprise identity/storage patterns |
| Neon transactional DB | Read replicas / sharding |
| TimescaleDB where useful | Data platform / warehouse |
| Redis for cache + locks | Advanced distributed job infrastructure |
| Mono first; provider abstraction | Plaid / Yodlee / QuickBooks / Xero expansion |
| One solid forecasting baseline | Model ensemble, automated model selection |

MVP rule: do not build infrastructure for a problem the product does not yet have.

### 14.1 Reduced free-tier MVP stack (decided 2026-10-08)

Constraint: free tiers only, solo builder, no deadline. The sections above stay as the long-term target. The first build uses:

| Concern | MVP choice | Deferred until needed |
|---|---|---|
| Mobile | Flutter | |
| Backend | Go modular monolith | Service extraction |
| Worker | Runs inside the API process (Render has no free background workers) | Separate `cmd/worker` deployment |
| Transactional DB | Neon PostgreSQL (dev branch for development) | Read replicas |
| Time-series | Plain Postgres tables, index on (business_id, date) | TimescaleDB |
| Cache, locks, rate limits | Postgres jobs table with leases, in-memory rate limiting | Redis |
| Forecasting | Baseline model inside Go, backtested against a naive baseline | Python/FastAPI ML service |
| Auth, files | Supabase Auth + Storage | |
| Bank data | Mono sandbox, CSV import, seeded demo mode | Live Mono (paid plan, needs approval), other providers |
| Hosting | Render free web service (sleeps after 15 min idle) | Cloud Run or paid hosting |
| Charts | Flutter fl_chart over pre-shaped API series (Lane 3) | |
| Observability | Structured logs, Sentry free tier | Prometheus, Grafana, Loki, OpenTelemetry |
| DB integration tests | Throwaway Postgres in Docker | |

Design rule for deferred parts: keep cache, rate limiting, and time-series reads behind small interfaces so adding Redis or TimescaleDB later touches one place.

Accuracy rule: a forecast must beat a naive baseline (for example "same as last week") on a rolling backtest. No fixed percentage target.

---

## 15. Engineering Sequence

1. Domain model
2. Data ownership decisions
3. ERD
4. Integration contract (provider-neutral)
5. Financial pipeline (webhook verify, idempotency, retries, normalization, dedup, reconcile)
6. Forecasting design (baseline, features, metrics, confidence, versioning)
7. Prove the forecast on realistic data (backtest harness, seeded Nigerian SME data)
8. Scenario engine (hypothetical adjustments, no actuals modified)
9. Security / threat model
10. API contracts
11. Deployment (dev / staging / prod, CI/CD, migrations, secrets, monitoring, rollback)
12. Implementation

---

## 16. Non-Negotiable Principles

1. One authoritative transactional source of truth (Neon).
2. Actuals are never overwritten by forecasts or scenarios.
3. Every provider integration is idempotent.
4. Every async job has retry and failure handling.
5. Authorization belongs in the backend, not the mobile UI.
6. Forecasts are reproducible from a defined input snapshot and model version.
7. Uncertainty is always visible; false precision is dangerous.
8. No microservices without a concrete scaling or ownership reason.
9. No infrastructure without a real requirement.
10. Observability answers operational questions, not vanity dashboards.
11. Security and auditability are part of the domain architecture, not final polish.
12. Facts in the database. Rules in code. History in the audit log.

---

## 17. Glossary

| Term | Meaning |
|---|---|
| Modular monolith | One deployable backend split into clean internal modules |
| Source of truth | Authoritative place where the official record lives |
| Idempotency | Safe to process the same request twice without duplicate effects |
| Webhook | Provider-initiated HTTP notification of a change |
| Canonical model | Internal standard representation regardless of provider |
| Forecast | Model-based estimate of future values, not an actual |
| Confidence interval | Range representing uncertainty around a prediction |
| Backtesting | Testing a forecasting approach against historical data |
| Dead-letter | Terminal state for a job that exhausted all retries |
| Lease | Time-limited claim on a job; expires if the worker stops heartbeating |
| FK / PK / UQ | Foreign key / primary key / unique constraint |

---

## 18. Final Architecture Summary

The strongest version of this project is not the one with the most technologies. It is the one where every technology has a clear responsibility and financial data remains trustworthy from ingestion through forecasting and recommendations.

- Flutter handles the experience.
- Load Balancer handles entry, TLS, routing, rate limiting.
- Go API is the business authority.
- Go Worker executes durable async jobs from the same codebase.
- Supabase Auth handles identity and sessions.
- Supabase Storage handles files.
- Neon is the transactional source of truth.
- TimescaleDB handles time-series and analytical workloads.
- Redis accelerates temporary work but never owns financial truth.
- PgBouncer / Neon Pooler multiplexes database connections.
- Python / FastAPI owns forecasting and model evaluation.
- Providers sit behind a normalized integration gateway.
- OpenTelemetry + Prometheus + Grafana + Loki + Sentry provide visibility.
- No S3/GCS is required for MVP.

The next artifact is the code. The architecture is stable.

---

## 19. AI Features

Three lanes. Each has a hard rule so that AI never touches the numbers or the permissions.

### Lane 1: Deterministic ML (later)

Cash flow forecasting beyond the baseline (Prophet, ARIMA, gradient boosting), anomaly detection, transaction categorization, recurring obligation detection, customer payment behavior.

Rule: never an LLM. Must be backtested and versioned. Deferred until the baseline fails to beat the naive forecast on the backtest, or until categorization needs a trained model.

### Lane 2: LLM with guardrails (Phase 2)

Chatbot that explains forecasts. Later candidates: natural-language scenario parsing, alert explanations, invoice/receipt extraction (user-confirmed), weekly digest. Phase 2 ships the chatbot only.

Rules:

- The LLM explains, parses, and summarizes. It never computes money, never queries the database, never triggers jobs, never overrides authorization.
- Grounded context: the Go API authorizes the request, fetches the figures, and passes only that business's pre-shaped data to the model. The model has no tools and no DB access.
- Numeric check: every figure in a reply must appear in the context Go supplied. A reply with an unsupported number is rejected and replaced with a safe fallback.
- Untrusted text: transaction narrations, invoice text, and uploaded receipts are user-controlled. They reach the model as quoted data, never as instructions, and the system prompt says so.
- Expensive endpoint: chat is rate limited per user and per business, has a per-user daily cap, and a global spend cap.
- Provider behind an interface (`LLMClient`), so the provider can change without touching callers.
- Data residency and training: sending real customer financial data to an LLM provider needs consent, and disclosure to non-Nigerian participants needs CBN approval under the open banking guidelines. Free tiers may use inputs to improve the provider's products (Google's Gemini free tier states this). Until that is reviewed, the chatbot runs on seeded demo data only.

Implementation order: Go calls the LLM API directly. No Python is needed for Lane 2.

### Lane 3: Visualization (MVP)

Flutter with `fl_chart`: forecast with confidence band, baseline vs scenario overlay, cash position over time, inflow/outflow bars, category breakdown, invoice aging, forecast accuracy.

Chart rules:

- Actuals solid, forecast dashed, uncertainty band translucent.
- Never show a forecast line without a confidence band.
- The danger zone is shaded below the operating reserve, not below zero.
- Flutter never computes aggregates. The API returns pre-shaped series. Charts render API data.

### Python service plan

One shared `ai-service` (Python/FastAPI) when Lane 1 arrives, hosting forecasting and categorization. Not two services. The LLM client stays in Go unless there is a reason to move it.

### New endpoints

```text
POST   /api/v1/businesses/{id}/chat
GET    /api/v1/businesses/{id}/chat/conversations
GET    /api/v1/businesses/{id}/chat/conversations/{cid}
DELETE /api/v1/businesses/{id}/chat/conversations/{cid}
GET    /api/v1/businesses/{id}/charts/cash-position
GET    /api/v1/businesses/{id}/charts/forecast
GET    /api/v1/businesses/{id}/charts/cash-flow
GET    /api/v1/businesses/{id}/charts/categories
GET    /api/v1/businesses/{id}/charts/forecast-accuracy
GET    /api/v1/businesses/{id}/charts/invoice-aging
```

### New authorization actions

| Action | owner | admin | accountant | viewer |
|---|---|---|---|---|
| use_chatbot | ✅ | ✅ | ✅ | ✅ |
| view_charts | ✅ | ✅ | ✅ | ✅ |

### New Neon tables

`chat_conversations`, `chat_messages`, `weekly_digests` (the last one only when the digest ships).

### New job types (Phase 2 and later)

`extract_invoice_data`, `explain_alert`, `generate_weekly_digest`. None ships in the MVP.

### Phasing

| Phase | Ships |
|---|---|
| MVP | Lane 3 charts, baseline forecast in Go |
| Phase 2 | Lane 2 chatbot, called from Go, demo data only |
| Phase 3 | Lane 1 ML in a shared Python `ai-service`; other Lane 2 features if wanted |
