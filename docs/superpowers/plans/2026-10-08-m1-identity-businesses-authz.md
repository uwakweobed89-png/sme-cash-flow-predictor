# M1: Identity, Businesses, Authorization, Audit Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A signed-in user (Supabase JWT) can create a business, list their businesses, manage members by role, and every state change is authorized and written to an append-only audit log in the same transaction.

**Architecture:** `authn` verifies Supabase JWTs. `authz` holds the role/action matrix and a middleware that loads the caller's membership (404 for strangers, 403 for insufficient role). `business` owns persistence and the member-change rules. `audit` writes events through any pgx executor, so state change and audit row commit together. Everything sits behind the M0 router.

**Tech Stack:** Go, chi, pgx v5, goose (migrations), golang-jwt v5, keyfunc v3 (JWKS), google/uuid, golang.org/x/time/rate, testcontainers-go (tests).

**Spec:** `docs/MASTER_ARCHITECTURE.md` sections 8, 9, 11. Roadmap: `docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md` (M1). Depends on M0 (`2026-10-08-m0-skeleton.md`).

## Global Constraints

- Default deny. A missing (role, action) cell is a deny.
- A business the caller has no membership in returns **404**. A member without the needed role returns **403**. Neither response leaks data or hints that the other case exists.
- Every state change and its audit row commit in ONE transaction. A denied state-changing request writes a `denied` audit row.
- `audit_events` is append-only, enforced in the database (trigger), not by convention.
- Request bodies: strict JSON (unknown fields rejected), 1 MiB cap. Business name 1 to 120 characters after trimming.
- IDs are UUIDs. A malformed `business_id` in a path returns 404.
- One currency per business: `NGN` only in the MVP (database CHECK).
- Errors use the M0 envelope. No SQL, driver text, or stack traces reach clients.
- Rate limit: authenticated 600 req/min per user, writes 60 req/min per user, anonymous 60 req/min per IP; 429 with the `rate_limited` code.
- Supabase signing algorithm must be confirmed before Task 3 (see Owner Decisions).
- Code is uncompiled until executed. Confirm any third-party API with `go doc` against the installed version.

## Owner Decisions Needed Before Starting (flagged: auth and permissions)

1. **Supabase project exists and its URL is in `.env`.** Check Project Settings, JWT signing keys: if the project uses **asymmetric signing keys** (ES256 or RS256) the plan works as written via the JWKS endpoint. If it still uses the legacy **HS256 shared secret**, Task 3 changes (HMAC verification with the secret held in an env var). Do not guess; look.
2. **Member-change rules that the architecture matrix does not state.** The matrix lets `admin` change roles and remove members, which would let an admin demote or remove an owner or make themselves owner. This plan adds three invariants beyond the doc: (a) a caller cannot change their own role; (b) only an `owner` may grant the owner role, demote an owner, or remove an owner; (c) the last owner can never be removed or demoted. Approve these, or the plan is changed before Task 6.
3. **Members are added by `user_id`, not by email.** Inviting by email needs the Supabase admin API and an email flow, which is deferred. Known limitation: a `user_id` that does not exist in Supabase can be added; it has no effect until such a user exists. Recorded in `TODO.md`.

## Review Focus

1. **Stranger vs member-without-role** (Review Focus 4 of the roadmap): user B probing user A's `business_id` gets 404 on every endpoint; a viewer attempting a write gets 403 and a `denied` audit row. Task 8 integration test.
2. **Concurrent last-owner removal**: two owners removing each other at the same time must not leave a business with zero owners. Task 6 uses row locks; Task 8 tests it with concurrent requests.
3. **Token attacks**: expired token, wrong audience, wrong issuer, `alg: none`, HS256 signed with the public key bytes (algorithm confusion), non-UUID `sub`, missing `exp`. Task 3.
4. **Audit append-only**: `UPDATE`, `DELETE`, and `TRUNCATE` on `audit_events` all fail. Task 1.
5. **Duplicate membership and double-click create**: adding the same user twice returns 409; creating a business twice creates two businesses (no idempotency key in M1; noted).
6. **Soft-deleted business**: after delete, every route for it returns 404 and it disappears from the list. Task 7.
7. **Oversized or malformed JSON**: 400 or 413-class rejection, never a panic. Task 5 helper.

---

## File Structure

```text
migrations/embed.go
migrations/00001_core_identity.sql
internal/db/migrate.go            + migrate_test.go
internal/db/tx.go
internal/authz/matrix.go          + matrix_test.go
internal/authn/verifier.go        + verifier_test.go
internal/authn/middleware.go      + middleware_test.go
internal/testutil/jwt.go
internal/audit/audit.go           + audit_test.go
internal/httpx/decode.go          + decode_test.go
internal/business/model.go
internal/business/rules.go        + rules_test.go
internal/business/service.go      + service_test.go
internal/business/handlers.go
internal/authz/middleware.go
internal/ratelimit/limiter.go     + limiter_test.go
internal/server/server.go         (modify)
internal/server/integration_test.go
```

---

### Task 1: Core schema, migration runner, append-only audit

**Files:**
- Create: `migrations/embed.go`, `migrations/00001_core_identity.sql`, `internal/db/migrate.go`, `internal/db/tx.go`
- Test: `internal/db/migrate_test.go`

**Dependencies (owner approval):** `github.com/pressly/goose/v3` (migrations runner, small), `github.com/jackc/pgx/v5/stdlib` (part of pgx, used so goose can use database/sql).

**Interfaces:**
- Produces:
  - `func db.Migrate(ctx context.Context, dsn string) error`
  - `func db.WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error`
  - Tables `businesses`, `memberships`, `audit_events`.

- [ ] **Step 1: Write the failing migration test**

```go
// internal/db/migrate_test.go
package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func migratedPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func TestMigrateIsRepeatable(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, dsn); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
}

func TestMembershipUniquePerUserAndBusiness(t *testing.T) {
	pool, ctx := migratedPool(t)
	var businessID string
	if err := pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&businessID); err != nil {
		t.Fatal(err)
	}
	userID := "11111111-1111-1111-1111-111111111111"
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1,$2,'owner')`, userID, businessID); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1,$2,'viewer')`, userID, businessID)
	if err == nil {
		t.Fatal("duplicate membership must be rejected")
	}
}

func TestBusinessRejectsOtherCurrenciesAndBadRoles(t *testing.T) {
	pool, ctx := migratedPool(t)
	if _, err := pool.Exec(ctx, `INSERT INTO businesses (name, currency, created_by) VALUES ('x','USD', gen_random_uuid())`); err == nil {
		t.Fatal("non-NGN currency must be rejected in the MVP")
	}
	var businessID string
	_ = pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&businessID)
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES (gen_random_uuid(), $1, 'superuser')`, businessID); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}

func TestAuditEventsAreAppendOnly(t *testing.T) {
	pool, ctx := migratedPool(t)
	if _, err := pool.Exec(ctx, `INSERT INTO audit_events (entity_type, action, result, request_id) VALUES ('business','create_business','allowed','r1')`); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"update":   `UPDATE audit_events SET action = 'tampered'`,
		"delete":   `DELETE FROM audit_events`,
		"truncate": `TRUNCATE audit_events`,
	} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s should fail with an append-only error, got %v", name, err)
		}
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/db/ -run 'Migrate|Membership|Business|Audit' -v`
Expected: FAIL (`undefined: Migrate`).

- [ ] **Step 3: Write the migration**

```sql
-- migrations/00001_core_identity.sql
-- +goose Up
CREATE TABLE businesses (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    currency    char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    created_by  uuid NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

CREATE TABLE memberships (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL,
    business_id uuid NOT NULL REFERENCES businesses (id),
    role        text NOT NULL CHECK (role IN ('owner', 'admin', 'accountant', 'viewer')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, business_id)
);
CREATE INDEX memberships_business_idx ON memberships (business_id);

CREATE TABLE audit_events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id  uuid,
    user_id      uuid,
    entity_type  text NOT NULL,
    entity_id    text,
    action       text NOT NULL,
    result       text NOT NULL CHECK (result IN ('allowed', 'denied')),
    before_state jsonb,
    after_state  jsonb,
    request_id   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_business_idx ON audit_events (business_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION audit_events_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER audit_events_no_row_change
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_immutable();

CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_events_immutable();

-- +goose Down
DROP TRIGGER audit_events_no_truncate ON audit_events;
DROP TRIGGER audit_events_no_row_change ON audit_events;
DROP FUNCTION audit_events_immutable();
DROP TABLE audit_events;
DROP TABLE memberships;
DROP TABLE businesses;
```

`businesses.created_by` has no foreign key because users live in Supabase.

- [ ] **Step 4: Write the runner and transaction helper**

```go
// migrations/embed.go
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
```

```go
// internal/db/migrate.go
package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/migrations"
)

// Migrate applies all pending migrations. Use a direct (non-pooled) connection string.
func Migrate(ctx context.Context, dsn string) error {
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open for migrate: %w", err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set dialect: %w", err)
	}
	if err := goose.UpContext(ctx, sqlDB, "."); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
```

```go
// internal/db/tx.go
package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WithTx runs fn in a transaction, committing on nil and rolling back otherwise.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

- [ ] **Step 5: Install and confirm APIs, then run**

Run:
```bash
go get github.com/pressly/goose/v3
go doc github.com/pressly/goose/v3 UpContext
go doc github.com/pressly/goose/v3 SetBaseFS
go test ./internal/db/ -v
```
Expected: the three goose symbols exist (adjust `migrate.go` if not), then all tests PASS.

- [ ] **Step 6: Commit**

```bash
git add migrations internal/db go.mod go.sum
git commit -m "feat(db): add core schema and migration runner"
```

---

### Task 2: Authorization matrix

**Files:**
- Create: `internal/authz/matrix.go`
- Test: `internal/authz/matrix_test.go`

**Interfaces:**
- Produces:
  - `type Role string` with `RoleOwner`, `RoleAdmin`, `RoleAccountant`, `RoleViewer`
  - `type Action string` with one constant per row of architecture section 9
  - `func Can(role Role, action Action) bool`
  - `func ParseRole(s string) (Role, bool)`

- [ ] **Step 1: Write the failing test (independent copy of the doc table)**

```go
// internal/authz/matrix_test.go
package authz

import "testing"

// expected is written out independently from matrix.go so a typo in one is caught by the other.
// Columns: owner, admin, accountant, viewer.
var expected = map[Action]string{
	"view_business":             "oaav",
	"edit_business_settings":    "oa--",
	"delete_business":           "o---",
	"view_members":              "oaav",
	"invite_member":             "oa--",
	"change_member_role":        "oa--",
	"remove_member":             "oa--",
	"view_provider_connections": "oaav",
	"connect_provider":          "oa--",
	"disconnect_provider":       "oa--",
	"trigger_manual_sync":       "oaa-",
	"view_transactions":         "oaav",
	"view_invoices":             "oaav",
	"upload_invoice":            "oaa-",
	"edit_invoice":              "oaa-",
	"delete_invoice":            "oa--",
	"view_forecast":             "oaav",
	"run_forecast":              "oaa-",
	"view_forecast_history":     "oaav",
	"view_scenarios":            "oaav",
	"create_scenario":           "oaa-",
	"delete_scenario":           "oa--",
	"view_alerts":               "oaav",
	"acknowledge_alert":         "oaa-",
	"view_recommendations":      "oaav",
	"view_audit_log":            "oa--",
	"use_chatbot":               "oaav",
	"view_charts":               "oaav",
}

var roles = []Role{RoleOwner, RoleAdmin, RoleAccountant, RoleViewer}

func TestMatrixMatchesArchitectureTable(t *testing.T) {
	for action, cells := range expected {
		if len(cells) != len(roles) {
			t.Fatalf("bad test row for %s", action)
		}
		for i, role := range roles {
			want := cells[i] != '-'
			if got := Can(role, action); got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", role, action, got, want)
			}
		}
	}
}

func TestMatrixHasNoUndocumentedActions(t *testing.T) {
	if len(matrix) != len(expected) {
		t.Fatalf("matrix has %d actions, architecture table has %d", len(matrix), len(expected))
	}
	for action := range matrix {
		if _, ok := expected[action]; !ok {
			t.Errorf("action %q is not in the architecture table", action)
		}
	}
}

func TestDefaultDeny(t *testing.T) {
	if Can(RoleOwner, "does_not_exist") {
		t.Error("unknown action must be denied even for owner")
	}
	if Can("superuser", "view_business") {
		t.Error("unknown role must be denied")
	}
	if Can("", "view_business") {
		t.Error("empty role must be denied")
	}
}

func TestParseRole(t *testing.T) {
	for _, name := range []string{"owner", "admin", "accountant", "viewer"} {
		if r, ok := ParseRole(name); !ok || string(r) != name {
			t.Errorf("ParseRole(%q) = %q, %v", name, r, ok)
		}
	}
	for _, bad := range []string{"", "OWNER", "root", "owner "} {
		if _, ok := ParseRole(bad); ok {
			t.Errorf("ParseRole(%q) should fail", bad)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/authz/ -v`
Expected: FAIL (`undefined: Can`).

- [ ] **Step 3: Write the matrix**

```go
// internal/authz/matrix.go
package authz

type Role string

const (
	RoleOwner      Role = "owner"
	RoleAdmin      Role = "admin"
	RoleAccountant Role = "accountant"
	RoleViewer     Role = "viewer"
)

func ParseRole(s string) (Role, bool) {
	switch Role(s) {
	case RoleOwner, RoleAdmin, RoleAccountant, RoleViewer:
		return Role(s), true
	}
	return "", false
}

type Action string

const (
	ViewBusiness           Action = "view_business"
	EditBusinessSettings   Action = "edit_business_settings"
	DeleteBusiness         Action = "delete_business"
	ViewMembers            Action = "view_members"
	InviteMember           Action = "invite_member"
	ChangeMemberRole       Action = "change_member_role"
	RemoveMember           Action = "remove_member"
	ViewProviderConnection Action = "view_provider_connections"
	ConnectProvider        Action = "connect_provider"
	DisconnectProvider     Action = "disconnect_provider"
	TriggerManualSync      Action = "trigger_manual_sync"
	ViewTransactions       Action = "view_transactions"
	ViewInvoices           Action = "view_invoices"
	UploadInvoice          Action = "upload_invoice"
	EditInvoice            Action = "edit_invoice"
	DeleteInvoice          Action = "delete_invoice"
	ViewForecast           Action = "view_forecast"
	RunForecast            Action = "run_forecast"
	ViewForecastHistory    Action = "view_forecast_history"
	ViewScenarios          Action = "view_scenarios"
	CreateScenario         Action = "create_scenario"
	DeleteScenario         Action = "delete_scenario"
	ViewAlerts             Action = "view_alerts"
	AcknowledgeAlert       Action = "acknowledge_alert"
	ViewRecommendations    Action = "view_recommendations"
	ViewAuditLog           Action = "view_audit_log"
	UseChatbot             Action = "use_chatbot"
	ViewCharts             Action = "view_charts"
)

var (
	everyone    = []Role{RoleOwner, RoleAdmin, RoleAccountant, RoleViewer}
	writers     = []Role{RoleOwner, RoleAdmin, RoleAccountant}
	managers    = []Role{RoleOwner, RoleAdmin}
	ownersOnly  = []Role{RoleOwner}
)

var matrix = map[Action][]Role{
	ViewBusiness:           everyone,
	EditBusinessSettings:   managers,
	DeleteBusiness:         ownersOnly,
	ViewMembers:            everyone,
	InviteMember:           managers,
	ChangeMemberRole:       managers,
	RemoveMember:           managers,
	ViewProviderConnection: everyone,
	ConnectProvider:        managers,
	DisconnectProvider:     managers,
	TriggerManualSync:      writers,
	ViewTransactions:       everyone,
	ViewInvoices:           everyone,
	UploadInvoice:          writers,
	EditInvoice:            writers,
	DeleteInvoice:          managers,
	ViewForecast:           everyone,
	RunForecast:            writers,
	ViewForecastHistory:    everyone,
	ViewScenarios:          everyone,
	CreateScenario:         writers,
	DeleteScenario:         managers,
	ViewAlerts:             everyone,
	AcknowledgeAlert:       writers,
	ViewRecommendations:    everyone,
	ViewAuditLog:           managers,
	UseChatbot:             everyone,
	ViewCharts:             everyone,
}

// Can reports whether role may perform action. Anything not listed is denied.
func Can(role Role, action Action) bool {
	for _, allowed := range matrix[action] {
		if allowed == role {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Run to verify pass**

Run: `gofmt -l internal/authz && go test ./internal/authz/ -v`
Expected: `gofmt` prints nothing (run `gofmt -w` first if it lists the file) and all tests PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/authz
git commit -m "feat(authz): add role action matrix"
```

---

### Task 3: JWT verification

**Files:**
- Create: `internal/authn/verifier.go`, `internal/testutil/jwt.go`
- Test: `internal/authn/verifier_test.go`

**Dependencies (owner approval):** `github.com/golang-jwt/jwt/v5` (JWT parsing and validation), `github.com/MicahParks/keyfunc/v3` (fetches and caches the Supabase JWKS), `github.com/google/uuid`.

Precondition: Owner Decision 1 (signing algorithm) is answered. This task assumes asymmetric keys (ES256 or RS256). If the project is HS256, replace the keyfunc with one returning the shared secret and allow only `HS256`; the tests change accordingly.

**Interfaces:**
- Produces:
  - `func authn.NewVerifier(kf jwt.Keyfunc, issuer string) *Verifier`
  - `func authn.NewJWKSVerifier(ctx context.Context, supabaseURL string) (*Verifier, error)`
  - `func (v *Verifier) Verify(raw string) (uuid.UUID, error)`
  - `testutil.NewIssuer(t) *Issuer` with `Verifier() *authn.Verifier`, `Token(sub uuid.UUID) string`, `TokenWith(claims jwt.MapClaims, opts ...) string`

- [ ] **Step 1: Write the test helper**

```go
// internal/testutil/jwt.go
package testutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
)

const (
	TestIssuer   = "https://test.supabase.co/auth/v1"
	TestAudience = "authenticated"
)

type Issuer struct {
	t   *testing.T
	key *ecdsa.PrivateKey
}

func NewIssuer(t *testing.T) *Issuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Issuer{t: t, key: key}
}

func (i *Issuer) Verifier() *authn.Verifier {
	return authn.NewVerifier(func(*jwt.Token) (any, error) { return &i.key.PublicKey, nil }, TestIssuer)
}

func (i *Issuer) Token(sub uuid.UUID) string {
	return i.TokenWith(jwt.MapClaims{
		"sub": sub.String(),
		"aud": TestAudience,
		"iss": TestIssuer,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	})
}

func (i *Issuer) TokenWith(claims jwt.MapClaims) string {
	i.t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodES256, claims).SignedString(i.key)
	if err != nil {
		i.t.Fatal(err)
	}
	return signed
}

// PublicKey exposes the verification key for algorithm-confusion tests.
func (i *Issuer) PublicKey() *ecdsa.PublicKey { return &i.key.PublicKey }
```

- [ ] **Step 2: Write the failing tests**

```go
// internal/authn/verifier_test.go
package authn_test

import (
	"crypto/x509"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func TestVerifyAcceptsValidToken(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	want := uuid.New()
	got, err := issuer.Verifier().Verify(issuer.Token(want))
	if err != nil || got != want {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
}

func TestVerifyRejectsBadTokens(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	verifier := issuer.Verifier()
	now := time.Now()
	valid := func() jwt.MapClaims {
		return jwt.MapClaims{
			"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": testutil.TestIssuer,
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}
	}

	mutate := func(f func(jwt.MapClaims)) string {
		c := valid()
		f(c)
		return issuer.TokenWith(c)
	}

	cases := map[string]string{
		"expired":        mutate(func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Hour).Unix() }),
		"missing exp":    mutate(func(c jwt.MapClaims) { delete(c, "exp") }),
		"wrong audience": mutate(func(c jwt.MapClaims) { c["aud"] = "anon" }),
		"wrong issuer":   mutate(func(c jwt.MapClaims) { c["iss"] = "https://evil.example/auth/v1" }),
		"sub not uuid":   mutate(func(c jwt.MapClaims) { c["sub"] = "admin" }),
		"missing sub":    mutate(func(c jwt.MapClaims) { delete(c, "sub") }),
		"garbage":        "not.a.jwt",
		"empty":          "",
	}

	// alg none
	noneTok, _ := jwt.NewWithClaims(jwt.SigningMethodNone, valid()).SignedString(jwt.UnsafeAllowNoneSignatureType)
	cases["alg none"] = noneTok

	// algorithm confusion: HS256 signed using the public key bytes as the secret
	pubBytes, _ := x509.MarshalPKIXPublicKey(issuer.PublicKey())
	hsTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, valid()).SignedString(pubBytes)
	cases["hs256 confusion"] = hsTok

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := verifier.Verify(raw); err == nil {
				t.Fatalf("%s token was accepted", name)
			}
		})
	}
}

func TestVerifyRejectsTokenSignedByAnotherKey(t *testing.T) {
	attacker := testutil.NewIssuer(t)
	victim := testutil.NewIssuer(t)
	if _, err := victim.Verifier().Verify(attacker.Token(uuid.New())); err == nil {
		t.Fatal("token signed by a different key was accepted")
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go get github.com/golang-jwt/jwt/v5 github.com/google/uuid && go test ./internal/authn/ -v`
Expected: FAIL (`undefined: NewVerifier`).

- [ ] **Step 4: Write the verifier**

```go
// internal/authn/verifier.go
package authn

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	audience   = "authenticated"
	clockSkew  = 10 * time.Second
	jwksSuffix = "/auth/v1/.well-known/jwks.json"
	issuerPath = "/auth/v1"
)

type Verifier struct {
	keyfunc jwt.Keyfunc
	issuer  string
}

func NewVerifier(kf jwt.Keyfunc, issuer string) *Verifier {
	return &Verifier{keyfunc: kf, issuer: issuer}
}

// NewJWKSVerifier trusts the signing keys published by the Supabase project.
func NewJWKSVerifier(ctx context.Context, supabaseURL string) (*Verifier, error) {
	k, err := keyfunc.NewDefaultCtx(ctx, []string{supabaseURL + jwksSuffix})
	if err != nil {
		return nil, fmt.Errorf("load jwks: %w", err)
	}
	return NewVerifier(k.Keyfunc, supabaseURL+issuerPath), nil
}

// Verify returns the user id (the token subject) of a valid Supabase access token.
func (v *Verifier) Verify(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, errors.New("empty token")
	}
	token, err := jwt.Parse(raw, v.keyfunc,
		jwt.WithValidMethods([]string{"ES256", "RS256"}),
		jwt.WithAudience(audience),
		jwt.WithIssuer(v.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(clockSkew),
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid token: %w", err)
	}
	subject, err := token.Claims.GetSubject()
	if err != nil || subject == "" {
		return uuid.Nil, errors.New("token has no subject")
	}
	id, err := uuid.Parse(subject)
	if err != nil {
		return uuid.Nil, errors.New("token subject is not a uuid")
	}
	return id, nil
}
```

- [ ] **Step 5: Install keyfunc, confirm the API, run**

Run:
```bash
go get github.com/MicahParks/keyfunc/v3
go doc github.com/MicahParks/keyfunc/v3 NewDefaultCtx
go test ./internal/authn/ -v
```
Expected: `NewDefaultCtx` exists and returns a value with a `Keyfunc` method (adjust the constructor call if the installed version differs), then all token tests PASS. `NewJWKSVerifier` is exercised against the real project in Task 8's manual check, not in unit tests.

- [ ] **Step 6: Commit**

```bash
git add internal/authn internal/testutil go.mod go.sum
git commit -m "feat(authn): verify supabase access tokens"
```

---

### Task 4: Auth middleware

**Files:**
- Create: `internal/authn/middleware.go`
- Test: `internal/authn/middleware_test.go`

**Interfaces:**
- Consumes: `Verifier.Verify`, `httpx.WriteError`.
- Produces:
  - `type TokenVerifier interface { Verify(raw string) (uuid.UUID, error) }`
  - `func Middleware(v TokenVerifier) func(http.Handler) http.Handler`
  - `func UserIDFrom(ctx context.Context) (uuid.UUID, bool)`
  - `func WithUserID(ctx context.Context, id uuid.UUID) context.Context`

- [ ] **Step 1: Write the failing tests**

```go
// internal/authn/middleware_test.go
package authn_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func serve(t *testing.T, header string) (*httptest.ResponseRecorder, uuid.UUID) {
	t.Helper()
	issuer := testutil.NewIssuer(t)
	var seen uuid.UUID
	h := authn.Middleware(issuer.Verifier())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = authn.UserIDFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if header == "valid" {
		header = "Bearer " + issuer.Token(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	}
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, seen
}

func TestMiddlewarePassesUserIDToHandler(t *testing.T) {
	rec, seen := serve(t, "valid")
	if rec.Code != http.StatusNoContent || seen.String() != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("code=%d seen=%s", rec.Code, seen)
	}
}

func TestMiddlewareRejectsWithGenericMessage(t *testing.T) {
	for name, header := range map[string]string{
		"no header":       "",
		"wrong scheme":    "Basic abc",
		"bearer no token": "Bearer ",
		"garbage":         "Bearer not.a.jwt",
	} {
		t.Run(name, func(t *testing.T) {
			rec, _ := serve(t, header)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("code = %d", rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, `"unauthorized"`) || strings.Contains(strings.ToLower(body), "jwt") || strings.Contains(strings.ToLower(body), "signature") {
				t.Fatalf("body should be generic: %s", body)
			}
		})
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/authn/ -run Middleware -v`
Expected: FAIL (`undefined: Middleware`).

- [ ] **Step 3: Write the middleware**

```go
// internal/authn/middleware.go
package authn

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type TokenVerifier interface {
	Verify(raw string) (uuid.UUID, error)
}

type userKey struct{}

func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userKey{}, id)
}

func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userKey{}).(uuid.UUID)
	return id, ok
}

func Middleware(v TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := bearerToken(r)
			if !ok {
				deny(w, r)
				return
			}
			id, err := v.Verify(raw)
			if err != nil {
				deny(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), id)))
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}

func deny(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
}
```

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/authn/ -v`
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/authn
git commit -m "feat(authn): add bearer token middleware"
```

---

### Task 5: Audit writer and strict JSON decoding

**Files:**
- Create: `internal/audit/audit.go`, `internal/httpx/decode.go`
- Test: `internal/audit/audit_test.go`, `internal/httpx/decode_test.go`

**Interfaces:**
- Produces:
  - `type audit.Event struct { BusinessID, UserID *uuid.UUID; EntityType, EntityID, Action, Result, RequestID string; Before, After any }`
  - `type audit.Execer interface { Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) }`
  - `func audit.Write(ctx context.Context, q Execer, e Event) error` (works with a pool or a `pgx.Tx`)
  - `const audit.ResultAllowed, audit.ResultDenied`
  - `func httpx.DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error`

- [ ] **Step 1: Write the failing decode tests**

```go
// internal/httpx/decode_test.go
package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"
)

type sample struct {
	Name string `json:"name"`
}

func decode(body string) (sample, error) {
	var s sample
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	return s, DecodeJSON(httptest.NewRecorder(), req, &s)
}

func TestDecodeJSONAcceptsValid(t *testing.T) {
	s, err := decode(`{"name":"Shop"}`)
	if err != nil || s.Name != "Shop" {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestDecodeJSONRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field": `{"name":"a","role":"owner"}`,
		"trailing data": `{"name":"a"}{"name":"b"}`,
		"not json":      `hello`,
		"empty":         ``,
		"too large":     `{"name":"` + strings.Repeat("a", 2<<20) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := decode(body); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
```

- [ ] **Step 2: Write the failing audit test**

```go
// internal/audit/audit_test.go
package audit_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func TestWriteStoresEventWithStates(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	biz, user := uuid.New(), uuid.New()
	err = audit.Write(ctx, pool, audit.Event{
		BusinessID: &biz, UserID: &user,
		EntityType: "invoice", EntityID: "inv-1", Action: "delete_invoice",
		Result: audit.ResultAllowed, RequestID: "req-1",
		Before: map[string]string{"status": "unpaid"}, After: nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	var action, result, before string
	var after *string
	err = pool.QueryRow(ctx, `SELECT action, result, before_state::text, after_state::text FROM audit_events WHERE request_id='req-1'`).Scan(&action, &result, &before, &after)
	if err != nil {
		t.Fatal(err)
	}
	if action != "delete_invoice" || result != "allowed" || before != `{"status": "unpaid"}` || after != nil {
		t.Fatalf("stored wrong: %s %s %s %v", action, result, before, after)
	}
}

func TestWriteRejectsInvalidResult(t *testing.T) {
	if err := audit.Write(context.Background(), nil, audit.Event{Result: "maybe"}); err == nil {
		t.Fatal("an invalid result must be rejected before touching the database")
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/httpx/ ./internal/audit/ -v`
Expected: FAIL (`undefined: DecodeJSON`, `undefined: audit.Write`).

- [ ] **Step 4: Write both**

```go
// internal/httpx/decode.go
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxBodyBytes = 1 << 20

// DecodeJSON reads one JSON object, rejecting unknown fields, trailing data, and bodies over 1 MiB.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after JSON body")
	}
	return nil
}
```

```go
// internal/audit/audit.go
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	ResultAllowed = "allowed"
	ResultDenied  = "denied"
)

type Event struct {
	BusinessID *uuid.UUID
	UserID     *uuid.UUID
	EntityType string
	EntityID   string
	Action     string
	Result     string
	RequestID  string
	Before     any
	After      any
}

// Execer is satisfied by *pgxpool.Pool and pgx.Tx, so callers can audit inside their transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func Write(ctx context.Context, q Execer, e Event) error {
	if e.Result != ResultAllowed && e.Result != ResultDenied {
		return errors.New("audit: result must be allowed or denied")
	}
	before, err := marshalState(e.Before)
	if err != nil {
		return err
	}
	after, err := marshalState(e.After)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_events
			(business_id, user_id, entity_type, entity_id, action, result, before_state, after_state, request_id)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9)`,
		e.BusinessID, e.UserID, e.EntityType, e.EntityID, e.Action, e.Result, before, after, e.RequestID)
	if err != nil {
		return fmt.Errorf("audit: write event: %w", err)
	}
	return nil
}

func marshalState(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("audit: marshal state: %w", err)
	}
	return b, nil
}
```

Passing `[]byte(nil)` for a `jsonb` column inserts SQL NULL with pgx. Confirm in the audit test (`after` scans to nil).

- [ ] **Step 5: Run to verify pass**

Run: `go test ./internal/httpx/ ./internal/audit/ -v`
Expected: all PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/audit internal/httpx
git commit -m "feat(audit): add audit writer and strict json decoding"
```

---

### Task 6: Business domain, member-change rules, service

**Files:**
- Create: `internal/business/model.go`, `internal/business/rules.go`, `internal/business/service.go`
- Test: `internal/business/rules_test.go`, `internal/business/service_test.go`

Precondition: Owner Decision 2 approved.

**Interfaces:**
- Consumes: `authz.Role`, `audit.Write`, `db.WithTx`.
- Produces:
  - Types `Business{ID uuid.UUID; Name, Currency string; CreatedAt time.Time}`, `Member{UserID uuid.UUID; Role authz.Role; CreatedAt time.Time}`, `Caller{UserID uuid.UUID; Role authz.Role; RequestID string}`
  - Errors `ErrNotFound`, `ErrSelfRoleChange`, `ErrOwnerOnly`, `ErrLastOwner`, `ErrAlreadyMember`, `ErrInvalidName`
  - `func NewService(pool *pgxpool.Pool) *Service`
  - `(*Service).RoleFor(ctx, userID, businessID uuid.UUID) (authz.Role, error)` returning `authz.ErrNoMembership` for strangers
  - `Create(ctx, userID uuid.UUID, requestID, name string) (Business, error)`
  - `ListForUser(ctx, userID uuid.UUID) ([]Business, error)`
  - `Get(ctx, id uuid.UUID) (Business, error)`
  - `Update(ctx, c Caller, id uuid.UUID, name string) (Business, error)`
  - `Delete(ctx, c Caller, id uuid.UUID) error`
  - `ListMembers(ctx, businessID uuid.UUID) ([]Member, error)`
  - `AddMember(ctx, c Caller, businessID, userID uuid.UUID, role authz.Role) (Member, error)`
  - `ChangeRole(ctx, c Caller, businessID, target uuid.UUID, role authz.Role) (Member, error)`
  - `RemoveMember(ctx, c Caller, businessID, target uuid.UUID) error`
  - In `authz`: `var ErrNoMembership = errors.New("no membership")` (add to `internal/authz/matrix.go`).

- [ ] **Step 1: Add the sentinel error to authz**

Add to `internal/authz/matrix.go`:

```go
import "errors"

// ErrNoMembership means the caller has no active membership in the business.
var ErrNoMembership = errors.New("no membership")
```

- [ ] **Step 2: Write the failing rules tests**

```go
// internal/business/rules_test.go
package business

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

func TestCheckChange(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	owner := Caller{UserID: me, Role: authz.RoleOwner}
	admin := Caller{UserID: me, Role: authz.RoleAdmin}

	tests := []struct {
		name    string
		caller  Caller
		target  uuid.UUID
		current authz.Role
		next    authz.Role
		remove  bool
		owners  int
		want    error
	}{
		{"owner promotes viewer to admin", owner, other, authz.RoleViewer, authz.RoleAdmin, false, 1, nil},
		{"cannot change own role", owner, me, authz.RoleOwner, authz.RoleAdmin, false, 2, ErrSelfRoleChange},
		{"admin cannot grant owner", admin, other, authz.RoleViewer, authz.RoleOwner, false, 1, ErrOwnerOnly},
		{"admin cannot demote an owner", admin, other, authz.RoleOwner, authz.RoleViewer, false, 2, ErrOwnerOnly},
		{"admin cannot remove an owner", admin, other, authz.RoleOwner, "", true, 2, ErrOwnerOnly},
		{"owner can demote another owner when two exist", owner, other, authz.RoleOwner, authz.RoleAdmin, false, 2, nil},
		{"cannot demote the last owner", Caller{UserID: me, Role: authz.RoleOwner}, other, authz.RoleOwner, authz.RoleAdmin, false, 1, ErrLastOwner},
		{"cannot remove the last owner", owner, other, authz.RoleOwner, "", true, 1, ErrLastOwner},
		{"owner can leave when another owner exists", owner, me, authz.RoleOwner, "", true, 2, nil},
		{"last owner cannot leave", owner, me, authz.RoleOwner, "", true, 1, ErrLastOwner},
		{"admin can remove a viewer", admin, other, authz.RoleViewer, "", true, 1, nil},
		{"admin can leave", admin, me, authz.RoleAdmin, "", true, 1, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := checkChange(tc.caller, tc.target, tc.current, tc.next, tc.remove, tc.owners)
			if !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCleanName(t *testing.T) {
	good, err := cleanName("  Ade's Pharmacy  ")
	if err != nil || good != "Ade's Pharmacy" {
		t.Fatalf("got %q, %v", good, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 121)} {
		if _, err := cleanName(bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("cleanName(%q) should be ErrInvalidName, got %v", bad, err)
		}
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/business/ -run 'CheckChange|CleanName' -v`
Expected: FAIL (`undefined: checkChange`).

- [ ] **Step 4: Write model and rules**

```go
// internal/business/model.go
package business

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

type Business struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

type Member struct {
	UserID    uuid.UUID  `json:"user_id"`
	Role      authz.Role `json:"role"`
	CreatedAt time.Time  `json:"created_at"`
}

// Caller identifies who is acting. Role is the caller's role in the business being acted on.
type Caller struct {
	UserID    uuid.UUID
	Role      authz.Role
	RequestID string
}

var (
	ErrNotFound       = errors.New("not found")
	ErrSelfRoleChange = errors.New("you cannot change your own role")
	ErrOwnerOnly      = errors.New("only an owner can change owners")
	ErrLastOwner      = errors.New("a business must keep at least one owner")
	ErrAlreadyMember  = errors.New("already a member")
	ErrInvalidName    = errors.New("name must be 1 to 120 characters")
)
```

```go
// internal/business/rules.go
package business

import (
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

const maxNameRunes = 120

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes {
		return "", ErrInvalidName
	}
	return name, nil
}

// checkChange enforces the member-change invariants. owners is the current owner count,
// read under a row lock by the caller. For a removal, next is ignored.
func checkChange(caller Caller, target uuid.UUID, current, next authz.Role, remove bool, owners int) error {
	if !remove && caller.UserID == target {
		return ErrSelfRoleChange
	}
	touchesOwner := current == authz.RoleOwner || (!remove && next == authz.RoleOwner)
	if touchesOwner && caller.Role != authz.RoleOwner {
		return ErrOwnerOnly
	}
	losesOwner := current == authz.RoleOwner && (remove || next != authz.RoleOwner)
	if losesOwner && owners <= 1 {
		return ErrLastOwner
	}
	return nil
}
```

- [ ] **Step 5: Run to verify the rules pass**

Run: `go test ./internal/business/ -run 'CheckChange|CleanName' -v`
Expected: all PASS.

- [ ] **Step 6: Write the failing service tests (database)**

```go
// internal/business/service_test.go
package business_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func newService(t *testing.T) *business.Service {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return business.NewService(pool)
}

func TestCreateMakesCreatorOwnerAndAudits(t *testing.T) {
	svc, ctx, user := newService(t), context.Background(), uuid.New()
	biz, err := svc.Create(ctx, user, "req-1", "  Ade Pharmacy ")
	if err != nil {
		t.Fatal(err)
	}
	if biz.Name != "Ade Pharmacy" || biz.Currency != "NGN" {
		t.Fatalf("unexpected business %+v", biz)
	}
	role, err := svc.RoleFor(ctx, user, biz.ID)
	if err != nil || role != authz.RoleOwner {
		t.Fatalf("role = %q, %v", role, err)
	}
}

func TestStrangerHasNoMembership(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	biz, _ := svc.Create(ctx, uuid.New(), "r", "Shop")
	if _, err := svc.RoleFor(ctx, uuid.New(), biz.ID); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("want ErrNoMembership, got %v", err)
	}
	if _, err := svc.RoleFor(ctx, uuid.New(), uuid.New()); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("unknown business must look the same as a stranger, got %v", err)
	}
}

func TestSoftDeletedBusinessIsInvisible(t *testing.T) {
	svc, ctx, owner := newService(t), context.Background(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	c := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r2"}
	if err := svc.Delete(ctx, c, biz.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RoleFor(ctx, owner, biz.ID); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("deleted business must have no membership, got %v", err)
	}
	list, _ := svc.ListForUser(ctx, owner)
	if len(list) != 0 {
		t.Fatalf("deleted business still listed: %+v", list)
	}
}

func TestMemberLifecycleAndInvariants(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	owner, admin, viewer := uuid.New(), uuid.New(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	ownerC := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r"}

	if _, err := svc.AddMember(ctx, ownerC, biz.ID, admin, authz.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, ownerC, biz.ID, admin, authz.RoleViewer); !errors.Is(err, business.ErrAlreadyMember) {
		t.Fatalf("duplicate add: %v", err)
	}
	adminC := business.Caller{UserID: admin, Role: authz.RoleAdmin, RequestID: "r"}
	if _, err := svc.AddMember(ctx, adminC, biz.ID, viewer, authz.RoleOwner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("admin granting owner: %v", err)
	}
	if err := svc.RemoveMember(ctx, adminC, biz.ID, owner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("admin removing owner: %v", err)
	}
	if err := svc.RemoveMember(ctx, ownerC, biz.ID, owner); !errors.Is(err, business.ErrLastOwner) {
		t.Fatalf("last owner leaving: %v", err)
	}
	if _, err := svc.ChangeRole(ctx, ownerC, biz.ID, owner, authz.RoleAdmin); !errors.Is(err, business.ErrSelfRoleChange) {
		t.Fatalf("self role change: %v", err)
	}
}

func TestConcurrentLastOwnerRemovalLeavesAnOwner(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	a, b := uuid.New(), uuid.New()
	biz, _ := svc.Create(ctx, a, "r", "Shop")
	aC := business.Caller{UserID: a, Role: authz.RoleOwner, RequestID: "r"}
	bC := business.Caller{UserID: b, Role: authz.RoleOwner, RequestID: "r"}
	if _, err := svc.AddMember(ctx, aC, biz.ID, b, authz.RoleOwner); err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 2)
	go func() { errs <- svc.RemoveMember(ctx, aC, biz.ID, b) }()
	go func() { errs <- svc.RemoveMember(ctx, bC, biz.ID, a) }()
	<-errs
	<-errs

	members, err := svc.ListMembers(ctx, biz.ID)
	if err != nil {
		t.Fatal(err)
	}
	owners := 0
	for _, m := range members {
		if m.Role == authz.RoleOwner {
			owners++
		}
	}
	if owners < 1 {
		t.Fatalf("business was left with no owner: %+v", members)
	}
}
```

- [ ] **Step 7: Run to verify failure**

Run: `go test ./internal/business/ -v`
Expected: FAIL (`undefined: NewService`).

- [ ] **Step 8: Write the service**

```go
// internal/business/service.go
package business

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
)

const uniqueViolation = "23505"

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func (s *Service) RoleFor(ctx context.Context, userID, businessID uuid.UUID) (authz.Role, error) {
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT m.role FROM memberships m
		JOIN businesses b ON b.id = m.business_id
		WHERE m.user_id = $1 AND m.business_id = $2 AND b.deleted_at IS NULL`,
		userID, businessID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrNoMembership
	}
	if err != nil {
		return "", err
	}
	parsed, ok := authz.ParseRole(role)
	if !ok {
		return "", authz.ErrNoMembership
	}
	return parsed, nil
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, requestID, name string) (Business, error) {
	clean, err := cleanName(name)
	if err != nil {
		return Business{}, err
	}
	var biz Business
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO businesses (name, created_by) VALUES ($1, $2)
			RETURNING id, name, currency, created_at`, clean, userID).
			Scan(&biz.ID, &biz.Name, &biz.Currency, &biz.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, 'owner')`, userID, biz.ID); err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Event{
			BusinessID: &biz.ID, UserID: &userID, EntityType: "business", EntityID: biz.ID.String(),
			Action: "create_business", Result: audit.ResultAllowed, RequestID: requestID, After: biz,
		})
	})
	return biz, err
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]Business, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.id, b.name, b.currency, b.created_at
		FROM businesses b JOIN memberships m ON m.business_id = b.id
		WHERE m.user_id = $1 AND b.deleted_at IS NULL
		ORDER BY b.created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Business{}
	for rows.Next() {
		var b Business
		if err := rows.Scan(&b.ID, &b.Name, &b.Currency, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Business, error) {
	var b Business
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, currency, created_at FROM businesses WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&b.ID, &b.Name, &b.Currency, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Business{}, ErrNotFound
	}
	return b, err
}

func (s *Service) Update(ctx context.Context, c Caller, id uuid.UUID, name string) (Business, error) {
	clean, err := cleanName(name)
	if err != nil {
		return Business{}, err
	}
	var before, after Business
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, name, currency, created_at FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).
			Scan(&before.ID, &before.Name, &before.Currency, &before.CreatedAt); err != nil {
			return notFoundOr(err)
		}
		if err := tx.QueryRow(ctx, `
			UPDATE businesses SET name = $2, updated_at = now() WHERE id = $1
			RETURNING id, name, currency, created_at`, id, clean).
			Scan(&after.ID, &after.Name, &after.Currency, &after.CreatedAt); err != nil {
			return err
		}
		return auditAllowed(ctx, tx, c, id, "business", id.String(), "edit_business_settings", before, after)
	})
	return after, err
}

func (s *Service) Delete(ctx context.Context, c Caller, id uuid.UUID) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE businesses SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return auditAllowed(ctx, tx, c, id, "business", id.String(), "delete_business", nil, nil)
	})
}

func (s *Service) ListMembers(ctx context.Context, businessID uuid.UUID) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, role, created_at FROM memberships WHERE business_id = $1 ORDER BY created_at LIMIT 200`, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		var role string
		if err := rows.Scan(&m.UserID, &role, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Role = authz.Role(role)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) AddMember(ctx context.Context, c Caller, businessID, userID uuid.UUID, role authz.Role) (Member, error) {
	if _, ok := authz.ParseRole(string(role)); !ok {
		return Member{}, ErrNotFound
	}
	if role == authz.RoleOwner && c.Role != authz.RoleOwner {
		return Member{}, ErrOwnerOnly
	}
	var m Member
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var r string
		err := tx.QueryRow(ctx, `
			INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, $3)
			RETURNING user_id, role, created_at`, userID, businessID, string(role)).Scan(&m.UserID, &r, &m.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return ErrAlreadyMember
			}
			return err
		}
		m.Role = authz.Role(r)
		return auditAllowed(ctx, tx, c, businessID, "membership", userID.String(), "invite_member", nil, m)
	})
	return m, err
}

func (s *Service) ChangeRole(ctx context.Context, c Caller, businessID, target uuid.UUID, role authz.Role) (Member, error) {
	if _, ok := authz.ParseRole(string(role)); !ok {
		return Member{}, ErrNotFound
	}
	var after Member
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		current, owners, err := lockMembership(ctx, tx, businessID, target)
		if err != nil {
			return err
		}
		if err := checkChange(c, target, current, role, false, owners); err != nil {
			return err
		}
		var r string
		if err := tx.QueryRow(ctx, `
			UPDATE memberships SET role = $3 WHERE business_id = $1 AND user_id = $2
			RETURNING user_id, role, created_at`, businessID, target, string(role)).Scan(&after.UserID, &r, &after.CreatedAt); err != nil {
			return err
		}
		after.Role = authz.Role(r)
		return auditAllowed(ctx, tx, c, businessID, "membership", target.String(), "change_member_role",
			map[string]string{"role": string(current)}, map[string]string{"role": r})
	})
	return after, err
}

func (s *Service) RemoveMember(ctx context.Context, c Caller, businessID, target uuid.UUID) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		current, owners, err := lockMembership(ctx, tx, businessID, target)
		if err != nil {
			return err
		}
		if err := checkChange(c, target, current, "", true, owners); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE business_id = $1 AND user_id = $2`, businessID, target); err != nil {
			return err
		}
		return auditAllowed(ctx, tx, c, businessID, "membership", target.String(), "remove_member",
			map[string]string{"role": string(current)}, nil)
	})
}

// lockMembership locks every owner row of the business (serialising concurrent owner changes),
// then returns the target's current role and the owner count.
func lockMembership(ctx context.Context, tx pgx.Tx, businessID, target uuid.UUID) (authz.Role, int, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id FROM memberships WHERE business_id = $1 AND role = 'owner' ORDER BY user_id FOR UPDATE`, businessID)
	if err != nil {
		return "", 0, err
	}
	owners := 0
	for rows.Next() {
		owners++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", 0, err
	}

	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id = $1 AND user_id = $2 FOR UPDATE`, businessID, target).Scan(&role)
	if err != nil {
		return "", 0, notFoundOr(err)
	}
	return authz.Role(role), owners, nil
}

func auditAllowed(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, entityType, entityID, action string, before, after any) error {
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, UserID: &c.UserID, EntityType: entityType, EntityID: entityID,
		Action: action, Result: audit.ResultAllowed, RequestID: c.RequestID, Before: before, After: after,
	})
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
```

Locking note for the concurrency test: both removals first lock all owner rows in `user_id` order. The second transaction waits for the first to commit, then re-reads the owner count (Postgres re-evaluates rows after the lock under READ COMMITTED), sees one owner, and fails with `ErrLastOwner`. If the test shows two owners removed, the lock query is not serialising; check isolation level and the `FOR UPDATE` clause before changing the test.

- [ ] **Step 9: Run to verify pass**

Run: `go test ./internal/business/ -v`
Expected: all PASS, including the concurrent test (run it with `-count=20` once to look for flakiness).

- [ ] **Step 10: Commit**

```bash
git add internal/business internal/authz
git commit -m "feat(business): add businesses, members and change rules"
```

---

### Task 7: Authorization middleware and HTTP handlers

**Files:**
- Create: `internal/authz/middleware.go`, `internal/business/handlers.go`
- Modify: `internal/server/server.go`

**Interfaces:**
- Consumes: `authn.UserIDFrom`, `authz.Can`, `authz.ErrNoMembership`, `audit.Write`, `business.Service`, `httpx.*`.
- Produces:
  - `type authz.RoleLookup interface { RoleFor(ctx context.Context, userID, businessID uuid.UUID) (Role, error) }`
  - `func authz.Require(lookup RoleLookup, auditor audit.Execer, logger *slog.Logger, action Action) func(http.Handler) http.Handler`
  - `func authz.RoleFrom(ctx context.Context) (Role, bool)`
  - `func authz.BusinessIDFrom(ctx context.Context) (uuid.UUID, bool)`
  - `func business.Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router)`
  - `server.Deps` gains `Verifier authn.TokenVerifier`, `Businesses *business.Service`, `Auditor audit.Execer`.

(Handlers are exercised by the integration test in Task 8, which is written first; this task makes it compile and pass.)

- [ ] **Step 1: Write the authorization middleware**

```go
// internal/authz/middleware.go
package authz

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type RoleLookup interface {
	RoleFor(ctx context.Context, userID, businessID uuid.UUID) (Role, error)
}

type ctxKey int

const (
	roleKey ctxKey = iota
	businessKey
)

func RoleFrom(ctx context.Context) (Role, bool) {
	r, ok := ctx.Value(roleKey).(Role)
	return r, ok
}

func BusinessIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(businessKey).(uuid.UUID)
	return id, ok
}

// Require resolves the business from the {business_id} path parameter, loads the caller's role,
// and enforces action. Strangers get 404; members lacking the action get 403 and, for
// state-changing methods, a denied audit event.
func Require(lookup RoleLookup, auditor audit.Execer, logger *slog.Logger, action Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authn.UserIDFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
				return
			}
			businessID, err := uuid.Parse(chi.URLParam(r, "business_id"))
			if err != nil {
				notFound(w, r)
				return
			}
			role, err := lookup.RoleFor(r.Context(), userID, businessID)
			if errors.Is(err, ErrNoMembership) {
				notFound(w, r)
				return
			}
			if err != nil {
				logger.Error("role lookup failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
				httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
				return
			}
			if !Can(role, action) {
				if isStateChanging(r.Method) {
					if err := audit.Write(r.Context(), auditor, audit.Event{
						BusinessID: &businessID, UserID: &userID, EntityType: "business", EntityID: businessID.String(),
						Action: string(action), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
					}); err != nil {
						logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
					}
				}
				httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
				return
			}
			ctx := context.WithValue(r.Context(), roleKey, role)
			ctx = context.WithValue(ctx, businessKey, businessID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}
```

- [ ] **Step 2: Write the handlers**

```go
// internal/business/handlers.go
package business

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type handlers struct {
	svc    *Service
	logger *slog.Logger
}

// Routes mounts the business endpoints under /businesses. The caller supplies authentication.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router) {
	h := &handlers{svc: svc, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Route("/{business_id}", func(r chi.Router) {
			r.With(req(authz.ViewBusiness)).Get("/", h.get)
			r.With(req(authz.EditBusinessSettings)).Patch("/", h.update)
			r.With(req(authz.DeleteBusiness)).Delete("/", h.delete)
			r.With(req(authz.ViewMembers)).Get("/members", h.listMembers)
			r.With(req(authz.InviteMember)).Post("/members", h.addMember)
			r.With(req(authz.ChangeMemberRole)).Patch("/members/{user_id}", h.changeRole)
			r.With(req(authz.RemoveMember)).Delete("/members/{user_id}", h.removeMember)
		})
	}
}

type nameBody struct {
	Name string `json:"name"`
}

type addMemberBody struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

type roleBody struct {
	Role string `json:"role"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	role, _ := authz.RoleFrom(r.Context())
	return Caller{UserID: userID, Role: role, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var body nameBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		badRequest(w, r)
		return
	}
	userID, _ := authn.UserIDFrom(r.Context())
	biz, err := h.svc.Create(r.Context(), userID, httpx.RequestIDFrom(r.Context()), body.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, biz)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	userID, _ := authn.UserIDFrom(r.Context())
	list, err := h.svc.ListForUser(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, list)
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	biz, err := h.svc.Get(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, biz)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) {
	var body nameBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		badRequest(w, r)
		return
	}
	biz, err := h.svc.Update(r.Context(), h.caller(r), h.businessID(r), body.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, biz)
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), h.caller(r), h.businessID(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	members, err := h.svc.ListMembers(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, members)
}

func (h *handlers) addMember(w http.ResponseWriter, r *http.Request) {
	var body addMemberBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		badRequest(w, r)
		return
	}
	role, ok := authz.ParseRole(body.Role)
	if !ok || body.UserID == uuid.Nil {
		unprocessable(w, r, "Provide a valid user_id and a role of owner, admin, accountant or viewer.")
		return
	}
	member, err := h.svc.AddMember(r.Context(), h.caller(r), h.businessID(r), body.UserID, role)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, member)
}

func (h *handlers) changeRole(w http.ResponseWriter, r *http.Request) {
	target, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var body roleBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		badRequest(w, r)
		return
	}
	role, ok := authz.ParseRole(body.Role)
	if !ok {
		unprocessable(w, r, "Role must be owner, admin, accountant or viewer.")
		return
	}
	member, err := h.svc.ChangeRole(r.Context(), h.caller(r), h.businessID(r), target, role)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, member)
}

func (h *handlers) removeMember(w http.ResponseWriter, r *http.Request) {
	target, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	if err := h.svc.RemoveMember(r.Context(), h.caller(r), h.businessID(r), target); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, ErrInvalidName):
		unprocessable(w, r, "Business name must be 1 to 120 characters.")
	case errors.Is(err, ErrSelfRoleChange):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You cannot change your own role.")
	case errors.Is(err, ErrOwnerOnly):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "Only an owner can change owners.")
	case errors.Is(err, ErrLastOwner):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "A business must keep at least one owner.")
	case errors.Is(err, ErrAlreadyMember):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "This user is already a member.")
	default:
		h.logger.Error("request failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}

func badRequest(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusBadRequest, "bad_request", "The request body is not valid.")
}

func unprocessable(w http.ResponseWriter, r *http.Request, message string) {
	httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", message)
}
```

- [ ] **Step 3: Wire the server**

Modify `internal/server/server.go`: extend `Deps` and mount the authenticated routes.

```go
// internal/server/server.go (changes)
type Deps struct {
	Logger     *slog.Logger
	DB         Pinger
	Verifier   authn.TokenVerifier
	Businesses *business.Service
	Auditor    audit.Execer
}
```

Add, after the `/readyz` route and before `NotFound`:

```go
	if deps.Verifier != nil && deps.Businesses != nil {
		r.Route("/api/v1", func(api chi.Router) {
			api.Use(authn.Middleware(deps.Verifier))
			api.Get("/me", func(w http.ResponseWriter, req *http.Request) {
				id, _ := authn.UserIDFrom(req.Context())
				httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"user_id": id.String()})
			})
			api.Route("/businesses", business.Routes(deps.Businesses, deps.Businesses, deps.Auditor, deps.Logger))
		})
	}
```

Add the imports for `authn`, `business`, and `audit`. The M0 server tests keep passing because `Verifier` and `Businesses` are optional.

Update `cmd/api/main.go` to build the pool-backed deps, run `db.Migrate` with the direct connection string before serving, and construct the verifier:

```go
	verifier, err := authn.NewJWKSVerifier(ctx, cfg.SupabaseURL)
	if err != nil {
		return err
	}
	if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}
	// ... after pool creation:
	Handler: server.New(server.Deps{
		Logger: logger, DB: pool, Verifier: verifier,
		Businesses: business.NewService(pool), Auditor: pool,
	}),
```

- [ ] **Step 4: Verify compile**

Run: `go build ./... && go vet ./...`
Expected: no errors. Run the full suite once the Task 8 test exists.

- [ ] **Step 5: Commit**

```bash
git add internal cmd
git commit -m "feat(api): add business and member endpoints"
```

---

### Task 8: End-to-end authorization and ownership tests

**Files:**
- Create: `internal/server/integration_test.go`

**Interfaces:**
- Consumes: everything above; `testutil.NewIssuer`.

This test is the proof for Review Focus 1, 2, 5, 6, 7 through the real HTTP stack.

- [ ] **Step 1: Write the integration test**

```go
// internal/server/integration_test.go
package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/server"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

type client struct {
	t      *testing.T
	h      http.Handler
	token  string
	userID uuid.UUID
}

func setup(t *testing.T) (func(name string) *client, func() int) {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	issuer := testutil.NewIssuer(t)
	handler := server.New(server.Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         pool,
		Verifier:   issuer.Verifier(),
		Businesses: business.NewService(pool),
		Auditor:    pool,
	})
	newClient := func(string) *client {
		id := uuid.New()
		return &client{t: t, h: handler, token: issuer.Token(id), userID: id}
	}
	countDenied := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE result = 'denied'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return newClient, countDenied
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func createBusiness(t *testing.T, c *client) string {
	t.Helper()
	rec := c.do("POST", "/api/v1/businesses", map[string]string{"name": "Ade Pharmacy"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create business = %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Data.ID
}

func TestRequiresAuthentication(t *testing.T) {
	newClient, _ := setup(t)
	anon := newClient("anon")
	anon.token = ""
	for _, path := range []string{"/api/v1/me", "/api/v1/businesses"} {
		if rec := anon.do("GET", path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
}

func TestStrangerGets404EverywhereAndLearnsNothing(t *testing.T) {
	newClient, _ := setup(t)
	owner, stranger := newClient("owner"), newClient("stranger")
	id := createBusiness(t, owner)
	missing := uuid.NewString()

	routes := []struct{ method, suffix string; body any }{
		{"GET", "", nil},
		{"PATCH", "", map[string]string{"name": "x"}},
		{"DELETE", "", nil},
		{"GET", "/members", nil},
		{"POST", "/members", map[string]string{"user_id": uuid.NewString(), "role": "viewer"}},
		{"PATCH", "/members/" + uuid.NewString(), map[string]string{"role": "viewer"}},
		{"DELETE", "/members/" + uuid.NewString(), nil},
	}
	for _, rt := range routes {
		real := stranger.do(rt.method, "/api/v1/businesses/"+id+rt.suffix, rt.body)
		fake := stranger.do(rt.method, "/api/v1/businesses/"+missing+rt.suffix, rt.body)
		bad := stranger.do(rt.method, "/api/v1/businesses/not-a-uuid"+rt.suffix, rt.body)
		for name, rec := range map[string]*httptest.ResponseRecorder{"real": real, "fake": fake, "bad": bad} {
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s (%s id) = %d, want 404", rt.method, rt.suffix, name, rec.Code)
			}
		}
		if real.Body.String() == "" || strings.Contains(real.Body.String(), "Ade Pharmacy") {
			t.Errorf("stranger response leaked data: %s", real.Body.String())
		}
	}
}

func TestViewerCannotWriteAndDenialIsAudited(t *testing.T) {
	newClient, countDenied := setup(t)
	owner, viewer := newClient("owner"), newClient("viewer")
	id := createBusiness(t, owner)

	add := owner.do("POST", "/api/v1/businesses/"+id+"/members", map[string]string{"user_id": viewer.userID.String(), "role": "viewer"})
	if add.Code != http.StatusCreated {
		t.Fatalf("add viewer = %d %s", add.Code, add.Body.String())
	}
	if rec := viewer.do("GET", "/api/v1/businesses/"+id, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer read = %d", rec.Code)
	}
	before := countDenied()
	if rec := viewer.do("PATCH", "/api/v1/businesses/"+id, map[string]string{"name": "Hacked"}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer write = %d, want 403", rec.Code)
	}
	if rec := viewer.do("DELETE", "/api/v1/businesses/"+id, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer delete = %d, want 403", rec.Code)
	}
	if got := countDenied(); got != before+2 {
		t.Fatalf("denied audit rows = %d, want %d", got, before+2)
	}
}

func TestAdminCannotTouchOwnersOrPromoteSelf(t *testing.T) {
	newClient, _ := setup(t)
	owner, admin := newClient("owner"), newClient("admin")
	id := createBusiness(t, owner)
	owner.do("POST", "/api/v1/businesses/"+id+"/members", map[string]string{"user_id": admin.userID.String(), "role": "admin"})

	base := "/api/v1/businesses/" + id + "/members/"
	if rec := admin.do("PATCH", base+owner.userID.String(), map[string]string{"role": "viewer"}); rec.Code != http.StatusForbidden {
		t.Errorf("admin demoting owner = %d", rec.Code)
	}
	if rec := admin.do("DELETE", base+owner.userID.String(), nil); rec.Code != http.StatusForbidden {
		t.Errorf("admin removing owner = %d", rec.Code)
	}
	if rec := admin.do("PATCH", base+admin.userID.String(), map[string]string{"role": "owner"}); rec.Code != http.StatusForbidden {
		t.Errorf("admin promoting self = %d", rec.Code)
	}
	if rec := owner.do("DELETE", base+owner.userID.String(), nil); rec.Code != http.StatusConflict {
		t.Errorf("last owner leaving = %d, want 409", rec.Code)
	}
}

func TestInputValidationAndSoftDelete(t *testing.T) {
	newClient, _ := setup(t)
	owner := newClient("owner")
	for name, body := range map[string]any{
		"empty name":    map[string]string{"name": "   "},
		"too long":      map[string]string{"name": strings.Repeat("a", 121)},
		"unknown field": map[string]string{"name": "Shop", "currency": "USD"},
	} {
		rec := owner.do("POST", "/api/v1/businesses", body)
		if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, rec.Code)
		}
	}
	id := createBusiness(t, owner)
	if rec := owner.do("DELETE", "/api/v1/businesses/"+id, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := owner.do("GET", "/api/v1/businesses/"+id, nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleted business GET = %d, want 404", rec.Code)
	}
	list := owner.do("GET", "/api/v1/businesses", nil)
	if strings.Contains(list.Body.String(), id) {
		t.Errorf("deleted business still listed")
	}
}

func TestErrorsNeverLeakInternals(t *testing.T) {
	newClient, _ := setup(t)
	owner := newClient("owner")
	rec := owner.do("POST", "/api/v1/businesses", map[string]string{"name": "Shop", "bogus": "x"})
	body := strings.ToLower(rec.Body.String())
	for _, banned := range []string{"pgx", "sql", "goroutine", ".go:", "panic"} {
		if strings.Contains(body, banned) {
			t.Errorf("response contains %q: %s", banned, rec.Body.String())
		}
	}
}
```

- [ ] **Step 2: Run to verify behavior**

Run: `go test ./internal/server/ -v`
Expected: all PASS. Any 5xx or a wrong status code is a real bug to fix in Tasks 5 to 7, not a test to loosen.

- [ ] **Step 3: Run the whole suite and static checks**

Run: `gofmt -l . && go vet ./... && go test ./... -count=1`
Expected: no `gofmt` output, no vet findings, all tests PASS.

- [ ] **Step 4: Manual check against the real Supabase project**

With owner-provided `.env` (never pasted into chat or committed):

1. Start the API: `go run ./cmd/api`.
2. In the Supabase dashboard (or a tiny script), sign in a test user and copy an access token.
3. `curl -s -H "Authorization: Bearer <token>" localhost:8080/api/v1/me`
   Expected: `{"data":{"user_id":"<uuid>"},"meta":{...}}`.
4. Same call with the token's last character changed. Expected: 401 with `unauthorized`.
5. `curl -s -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" -d '{"name":"My Shop"}' localhost:8080/api/v1/businesses`
   Expected: 201 with the new business.

This proves `NewJWKSVerifier` against the real project, which unit tests do not cover.

- [ ] **Step 5: Commit**

```bash
git add internal/server
git commit -m "test(server): prove authorization and ownership end to end"
```

---

### Task 9: Rate limiting

**Files:**
- Create: `internal/ratelimit/limiter.go`
- Test: `internal/ratelimit/limiter_test.go`
- Modify: `internal/server/server.go`, `internal/config/config.go` (add `TrustProxy bool`), `cmd/api/main.go`

**Dependency (owner approval):** `golang.org/x/time/rate` (token bucket, tiny, maintained by the Go team).

**Interfaces:**
- Produces:
  - `func ratelimit.New(rate rate.Limit, burst int) *Limiter`
  - `func (l *Limiter) Allow(key string) bool`
  - `func ratelimit.Middleware(l *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler`
  - `func ratelimit.ClientIP(r *http.Request, trustProxy bool) string`

- [ ] **Step 1: Write the failing tests**

```go
// internal/ratelimit/limiter_test.go
package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLimiterAllowsBurstThenBlocksPerKey(t *testing.T) {
	l := New(0.0001, 3) // refills far slower than the test runs
	for i := 0; i < 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("request %d should pass", i)
		}
	}
	if l.Allow("a") {
		t.Fatal("4th request should be blocked")
	}
	if !l.Allow("b") {
		t.Fatal("a different key has its own bucket")
	}
}

func TestMiddlewareReturns429Envelope(t *testing.T) {
	l := New(0.0001, 1)
	h := Middleware(l, func(*http.Request) string { return "k" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest("GET", "/", nil))
	second := httptest.NewRecorder()
	h.ServeHTTP(second, httptest.NewRequest("GET", "/", nil))
	if first.Code != http.StatusNoContent || second.Code != http.StatusTooManyRequests {
		t.Fatalf("codes = %d, %d", first.Code, second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Error("429 should carry Retry-After")
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.9:5555"
	req.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")

	if got := ClientIP(req, false); got != "10.0.0.9" {
		t.Errorf("untrusted proxy must ignore the header, got %q", got)
	}
	if got := ClientIP(req, true); got != "203.0.113.7" {
		t.Errorf("trusted proxy uses the LAST hop (added by our proxy), got %q", got)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go get golang.org/x/time/rate && go test ./internal/ratelimit/ -v`
Expected: FAIL (`undefined: New`).

- [ ] **Step 3: Write the limiter**

```go
// internal/ratelimit/limiter.go
package ratelimit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

const idleAfter = 10 * time.Minute

type entry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type Limiter struct {
	mu      sync.Mutex
	rate    rate.Limit
	burst   int
	entries map[string]*entry
	lastGC  time.Time
}

func New(r rate.Limit, burst int) *Limiter {
	return &Limiter{rate: r, burst: burst, entries: make(map[string]*entry), lastGC: time.Now()}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastGC) > idleAfter {
		for k, e := range l.entries {
			if now.Sub(e.lastSeen) > idleAfter {
				delete(l.entries, k)
			}
		}
		l.lastGC = now
	}
	e, ok := l.entries[key]
	if !ok {
		e = &entry{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.entries[key] = e
	}
	e.lastSeen = now
	return e.limiter.Allow()
}

func Middleware(l *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.Allow(keyFn(r)) {
				w.Header().Set("Retry-After", "60")
				httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests. Wait a minute and try again.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP returns the caller address. Behind a trusted proxy it uses the last X-Forwarded-For
// entry (the one our own proxy appended); earlier entries are client-controlled and spoofable.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if parts := strings.Split(r.Header.Get("X-Forwarded-For"), ","); len(parts) > 0 {
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
```

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/ratelimit/ -v`
Expected: all PASS.

- [ ] **Step 5: Wire it in**

In `config.go`, add `TrustProxy bool` read from `TRUST_PROXY` (`"true"` means true) with a test, default false; set it to `true` only on Render.

In `server.New`, add after `httpx.Recover`:

```go
	anon := ratelimit.New(rate.Every(time.Second), 60)           // 60 per minute per IP
	r.Use(ratelimit.Middleware(anon, func(req *http.Request) string {
		return "ip:" + ratelimit.ClientIP(req, deps.TrustProxy)
	}))
```

Inside the `/api/v1` route group, after `authn.Middleware`:

```go
	perUser := ratelimit.New(rate.Every(100*time.Millisecond), 600) // 600 per minute per user
	writes := ratelimit.New(rate.Every(time.Second), 60)            // 60 write requests per minute per user
	api.Use(ratelimit.Middleware(perUser, userKey))
	api.Use(writeLimit(writes))
```

where `userKey` returns `"user:" + id` from `authn.UserIDFrom` and `writeLimit` applies the writes limiter only to non-GET methods. Add `TrustProxy bool` to `server.Deps`.

Note for the executor: the anonymous per-IP limit also applies to authenticated traffic from one IP. Behind NAT many users can share an IP; if the integration tests or real use trip it, move the per-IP limiter to unauthenticated routes only (`/healthz` excluded) and rely on the per-user limits after authentication. Decide with the test, not by guessing.

- [ ] **Step 6: Re-run everything**

Run: `gofmt -l . && go vet ./... && go test ./... -count=1`
Expected: PASS. The integration suite creates fewer than 60 requests per client, so limits do not interfere.

- [ ] **Step 7: Commit**

```bash
git add internal cmd go.mod go.sum
git commit -m "feat(api): add rate limiting"
```

---

### Task 10: Review gate and handoff

**Files:**
- Modify: `PROJECT_STATUS.md`, `TODO.md`, `CHANGELOG.md`, `docs/SECURITY_LOG.md` (create if findings exist)

- [ ] **Step 1: Dispatch the reviewer agent on the M1 diff**

Use the `reviewer` agent (hostile code review plus adversarial security pass) over `git diff <M0 commit>..HEAD`. Give it the Global Constraints and Review Focus above. It must try: 404/403 distinguishability by timing or body, audit bypass paths, algorithm confusion, JSON edge cases, rate limit bypass via `X-Forwarded-For`, and the concurrent owner-removal race.

- [ ] **Step 2: Fix every confirmed finding**

Each confirmed security finding is appended to `docs/SECURITY_LOG.md` with its root cause and fix, then say whether a standing rule would have prevented it and draft the rule if missing. Re-run `go test ./... -count=1`.

- [ ] **Step 3: Update the handoff docs**

`PROJECT_STATUS.md`: M1 done, what was verified (list the manual Supabase check result honestly), what was not. `TODO.md`: add "invite member by email (needs Supabase admin API)", "idempotency key for business creation", "decide per-IP limit scope", "verify Neon pooled endpoint with pgx prepared statements". `CHANGELOG.md`: dated M1 entry with dependency versions.

- [ ] **Step 4: Commit**

```bash
git add PROJECT_STATUS.md TODO.md CHANGELOG.md docs
git commit -m "docs: record M1 completion"
```

Then ask the owner to review before M2.

---

## Self-review

- **Spec coverage:** roadmap M1 asks for businesses and memberships (Tasks 1, 6, 7), JWT verification (3, 4), the matrix with a test over every cell (2), middleware chain order (M0 RequestID and Recover, then rate limit and authn, then authz, handler; audit is in-transaction rather than a trailing middleware, a deliberate change recorded here), invariants (6), 404 versus 403 (7, 8), audit rows for allowed and denied calls (6, 7, 8).
- **Deviation from the architecture doc to record in section 11:** audit writes happen inside the handler's transaction (allowed) or in the authz middleware (denied), not as a post-handler middleware, because a post-handler write can fail after the state change already committed.
- **Placeholder scan:** no TBD steps. Unverified items are limited to third-party API names, each with a `go doc` check, and the Supabase signing algorithm, which is an explicit owner decision.
- **Type consistency:** `Caller`, `Business`, `Member`, `authz.RoleLookup`, `audit.Execer`, `Service` method signatures and the sentinel errors are used identically in Tasks 6 to 8. `server.Deps` fields match across Tasks 4, 7, 8, 9.
