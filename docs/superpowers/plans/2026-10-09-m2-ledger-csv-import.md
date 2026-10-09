# M2: Ledger and CSV Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A member with the right role can create a bank account for their business, upload a Nigerian bank-statement CSV, and get deduplicated, categorized transactions and a correct balance. Re-uploading the same statement changes nothing. A file that cannot be read exactly is rejected with row-level errors and saves nothing.

**Architecture:** `money` holds integer kobo and the strict Nigerian amount parser. `ingest/csv` (package `csvingest`) turns bytes into validated rows or row-level errors, with no database access. `ledger` owns accounts, transactions, the rule-based categorizer, and the import transaction (role re-check, insert with `ON CONFLICT DO NOTHING`, audit row, all in one transaction). Routes mount inside the existing `/businesses/{business_id}` router behind `authz.Require`, so authentication, the writes rate limit, the uniform 404 and denied-audit behaviour come from M1 unchanged.

**Tech Stack:** Go 1.27, chi, pgx v5 (`unnest` array inserts), goose, google/uuid, standard library `encoding/csv`, testcontainers-go (tests). No new third-party dependencies.

**Spec:** `docs/MASTER_ARCHITECTURE.md` sections 8, 9, 10, 11, 14.1. Roadmap: `docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md` (M2, Review Focus 2 and 3). Depends on M1 (`2026-10-08-m1-identity-businesses-authz.md`, merged; master head `24341e4` when this plan was written).

## Global Constraints

- Money is `int64` kobo plus currency `NGN`. No floats anywhere in a money path (no `float64`, no `strconv.ParseFloat`, no JSON numbers with fractions). One currency per business, `NGN` only (database CHECK).
- One amount is bounded to +/- 10,000,000,000,000 kobo (100 billion naira) by the parser and by a database CHECK. This keeps every sum far from int64 overflow; balances are still summed as `numeric` and range-checked in Go.
- All ids are UUIDs. A malformed id in a path returns 404.
- Default deny. Every new route declares its action through `authz.Require`. A business the caller has no membership in returns **404**; a member without the role returns **403** plus a `denied` audit row (state-changing methods only). Neither response leaks data.
- Every allowed state change writes its audit row **inside the same transaction** (`audit.Write` with the `pgx.Tx`). Denied rows use `audit.WriteDetached`. A rejected or invalid upload changes no state and writes no audit row (M1 convention: 400, 404, 409, 422 write no denied row).
- Import is **all or nothing**: any row error rejects the whole file with 422 and saves nothing.
- A CSV must parse exactly or be rejected with a row-level error (line number, column, code). Never guess: ambiguous dates, ambiguous amounts, exponent notation, extra decimals, and unknown currency symbols are errors.
- Upload limits: 5 MiB body (413 beyond), 10,000 data rows, 50 columns, 8 KiB per record, 100 reported errors, 4 concurrent imports per process. Raw `text/csv` body, not multipart.
- Errors use the M0/M1 envelope (`httpx.WriteError`). No SQL, driver text, internal paths, or stack traces reach clients; row errors use fixed messages. The database URL never appears in logs or errors (SECURITY_LOG: sanitised parser only; this plan adds no new DSN handling).
- Request bodies other than the CSV upload: `httpx.DecodeJSON` (strict, 1 MiB). Rate limits come from `server.New` (600 req/min per user, 60 writes/min per user); this plan adds nothing to them but proves the new routes are covered.
- Pagination is cursor-based, never offset: default 25, max 100.
- CSV formula injection decision: narrations are stored verbatim (apart from whitespace/control-character cleanup) and returned only as JSON, which spreadsheet software never evaluates. There is no export in M2. Any future CSV or XLSX export MUST prefix cells that begin with `=`, `+`, `-`, `@`, tab or carriage return with a single quote. Recorded in `TODO.md` and the architecture doc in Task 10.
- Code is uncompiled until executed. Confirm any third-party API with `go doc` against the installed version. Tests that use the database need Docker running.
- Work on a branch `m2-ledger` created from master. Before merge, run the whole-branch hostile review and adversarial security pass as a separate reviewer agent; append confirmed findings to `docs/SECURITY_LOG.md` (project rule).

## Owner decisions needed before starting

1. **Two new authorization actions (flagged: permissions).** The architecture matrix has no action for ledger writes. `upload_invoice` is about invoices and `trigger_manual_sync` is about providers, so reusing either would make the audit trail and any later role change misleading. This plan adds `create_financial_account` and `import_transactions`, both allowed for owner, admin and accountant, denied for viewer (same cells as `upload_invoice`). Reading uses the existing `view_transactions` (everyone). Approve, or tell me which existing action to reuse (the only same-cell candidate is `trigger_manual_sync`). Task 1 changes `internal/authz/matrix.go`, its test and the section 9 table; nothing else starts until this is approved.
2. **Dedupe key.** A CSV row is the same transaction when these match: posting date, signed amount in kobo, narration (lower-cased, whitespace collapsed, control characters removed), optional reference column (same normalisation), plus an **occurrence number** among identical rows in the same file (so two genuine identical POS charges on one day both survive, and re-importing the file gives them the same two keys). The running balance column is **not** part of the key. Consequence: if a bank later edits a narration, the edited row imports as a new row (a duplicate); there is no fuzzy matching. Changing this key later duplicates history, so confirm it now.
3. **All or nothing.** Any bad row rejects the whole file (422, nothing saved, up to 100 row errors listed). The alternative (import good rows, report bad ones) risks a silently wrong balance. Because re-import is idempotent, fixing the file and uploading it again is safe.
4. **Pending versus posted.** M2 treats every row as posted and does not read a status column. If the banks you use export pending rows, say so and send a sample; a status rule is then added before M2 is declared done.
5. **Currency.** NGN only. A `$`, `USD`, `GBP`, or any other symbol or code in an amount is a row error, never converted or ignored.
6. **Real CSV samples (needed before sign-off).** The header aliases, the three fixtures in this plan, and the categorizer keywords are my guesses at Nigerian statement shapes. They are synthetic, not copies of any bank's export. Send one or two redacted statements from the banks you care about (for example GTBank, Access, Zenith, Moniepoint, OPay). Unknown headers are rejected with `missing_header`, which is safe but may block a real file; footer rows such as "Total" or "Closing balance" are also rejected today.
7. **Date order.** Numeric dates are read as DD/MM/YYYY. A file proving month-first (for example `01/13/2026`) is rejected. A file whose numeric dates never show a day above 12 cannot be proven day-first, so the import succeeds with a `date_order_unconfirmed` warning in the response. Say if you would rather block those.
8. **Limits.** 5 MiB, 10,000 rows, 20 accounts per business, narrations over 500 characters rejected (not truncated), wrong delimiter (semicolon, tab, pipe) rejected rather than auto-detected. Confirm or change.

### Assumptions made (change any of these before starting)

- Upload is a raw request body with `Content-Type: text/csv` (also accepts `application/csv`, `application/vnd.ms-excel`, `text/plain`) to `POST /api/v1/businesses/{business_id}/accounts/{account_id}/imports`. The account comes from the path, so a foreign account id is just another 404.
- The opening balance of an account is supplied by the user at creation (default 0) because a statement slice does not say what came before it. Balance = opening balance + sum of transactions.
- The server-wide `ReadTimeout` is 15 s (cmd/api/main.go). A 5 MiB upload on a slow phone connection can exceed it, so the import handler extends its own read deadline to 90 s with `http.ResponseController`.
- Rows are never deleted or edited through the API in M2 (`Transactions: read-only in MVP`). Account rename, soft delete and import history listing are deferred (TODO.md).
- Categorizer keywords are mine, versioned (`CategorizerVersion = 1`), and unvalidated against real narrations.
- Raw upload bytes are not stored (only SHA-256, size and counts in the `imports` table). Supabase Storage is not used in M2.

## Review Focus

The five failure modes most likely to bite a real user, most likely first. Each has a pinning test in the task that owns the code.

1. **Silent misread of money or dates.** `1,250,000.50` read as `1.25`; a split debit/credit file where the unused column holds `0.00`; `05/01/2026` read month-first; `1e3` read as 1000; `-0.00` treated as a real amount. Pins: Task 2 (`TestParseNGNRejectsAmbiguousForms`, `TestParseNGNAcceptsNigerianForms`), Task 4 (`TestParseDateMonthFirstIsRejected`), Task 5 (`TestSplitColumnsRequireExactlyOneAmount`, hostile table).
2. **Duplicates or wrongly collapsed rows.** Re-import creating duplicates; reformatted re-export (BOM, CRLF, renamed headers, `₦` prefix) not matching; two genuine identical same-day rows merged into one; overlapping statements; two identical uploads racing; two overlapping uploads in different row order deadlocking. Pins: Task 4 (`TestAssignKeysKeepsGenuineRepeats`, `TestAssignKeysIgnoresFormatting`), Task 8 (`TestReimportIsIdempotent`, `TestReformattedReexportDoesNotDuplicate`, `TestOverlappingStatementsUnion`, `TestConcurrentIdenticalImports`, `TestOppositeRowOrderDoesNotDeadlock`).
3. **Cross-tenant reads or writes.** Business B importing into business A's account, reading A's transaction by id, replaying A's cursor, or filtering by A's `account_id`. Pins: Task 3 (composite foreign key test), Task 7 (`TestListNeverCrossesBusinesses`), Task 8 (`TestImportIntoForeignAccountIsNotFound`), Task 10 (`TestCrossTenantIsolation`).
4. **A half-applied import leaving a wrong balance.** Failure after some rows were inserted, or an audit write that fails after the data committed. Pins: Task 8 (`TestImportRollsBackWhenAuditFails`, `TestRejectedFileSavesNothing`), Task 10 (`TestImportRejectionIsRowLevelAndAtomic`).
5. **Resource exhaustion from hostile uploads.** Oversized file, one enormous row, too many rows or columns, binary garbage, many concurrent large uploads, a slow upload hitting the global read timeout. Pins: Task 5 (hostile table), Task 8 (`TestImportSlotsAreBounded`), Task 9 (read deadline extension), Task 10 (`TestOversizedUploadIs413`, `TestHostileUploadsNeverReturn5xx`).

Also covered (not in the top five): formula-injection storage decision (Task 5 `TestFormulaLookingNarrationIsStoredVerbatim`), substring miscategorisation (Task 6 `TestCategorizeMatchesWholeWordsOnly`), tampered cursors (Task 7), writes rate limit applies to the new routes (Task 9).

---

## File Structure

```text
migrations/00002_ledger.sql
internal/authz/matrix.go                       (modify: two actions)
internal/authz/matrix_test.go                  (modify)
internal/money/money.go                        + money_test.go
internal/db/ledger_schema_test.go
internal/ingest/csv/date.go                    + date_test.go
internal/ingest/csv/normalize.go               + normalize_test.go
internal/ingest/csv/key.go                     + key_test.go
internal/ingest/csv/header.go
internal/ingest/csv/parse.go                   + parse_test.go, hostile_test.go, golden_test.go
internal/ingest/csv/testdata/gtb_style.csv
internal/ingest/csv/testdata/naira_single_amount.csv
internal/ingest/csv/testdata/messy_narrations.csv
internal/ledger/categorize.go                  + categorize_test.go
internal/ledger/model.go
internal/ledger/service.go
internal/ledger/accounts.go
internal/ledger/transactions.go
internal/ledger/cursor.go                      + cursor_test.go
internal/ledger/import.go
internal/ledger/handlers.go
internal/ledger/testenv_test.go
internal/ledger/accounts_test.go
internal/ledger/transactions_test.go
internal/ledger/import_test.go
internal/ledger/import_internal_test.go
internal/httpx/response.go                     (modify: WriteErrorDetails)
internal/httpx/response_test.go                (modify)
internal/business/handlers.go                  (modify: variadic mounts)
internal/server/server.go                      (modify: Deps.Ledger, mount)
internal/server/routes_test.go                 (modify: route count, Deps)
internal/server/integration_test.go            (modify: Deps)
internal/server/ratelimit_test.go              (modify: Deps, one test)
internal/server/ledger_integration_test.go
cmd/api/main.go                                (modify: wire ledger)
docs/MASTER_ARCHITECTURE.md                    (modify: section 9 table, endpoint list, CSV contract)
CHANGELOG.md, PROJECT_STATUS.md, TODO.md       (modify)
```

---

### Task 1: Authorization actions for the ledger

Precondition: Owner Decision 1 approved. Flagged: this touches permissions.

**Files:**
- Modify: `internal/authz/matrix.go`, `internal/authz/matrix_test.go`, `docs/MASTER_ARCHITECTURE.md` (section 9 table)

**Interfaces:**
- Consumes: existing `authz.Action`, `matrix`, `writers`.
- Produces: `authz.CreateFinancialAccount` (`"create_financial_account"`), `authz.ImportTransactions` (`"import_transactions"`), both allowed for owner, admin, accountant.

- [ ] **Step 1: Write the failing test (extend the independent table)**

In `internal/authz/matrix_test.go`, add two rows to the `expected` map, directly after `"view_charts": "oaav",`:

```go
	"create_financial_account":  "oaa-",
	"import_transactions":       "oaa-",
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/authz/ -run Matrix -v`
Expected: FAIL (`TestMatrixHasNoUndocumentedActions`: matrix has 28 actions, table has 30; and `Can(owner, create_financial_account)` is false).

- [ ] **Step 3: Add the actions**

In `internal/authz/matrix.go`, add to the `const` block after `ViewCharts`:

```go
	CreateFinancialAccount Action = "create_financial_account"
	ImportTransactions     Action = "import_transactions"
```

and to the `matrix` map after `ViewCharts: everyone,`:

```go
	CreateFinancialAccount: writers,
	ImportTransactions:     writers,
```

- [ ] **Step 4: Update the architecture table**

In `docs/MASTER_ARCHITECTURE.md` section 9, add these two rows after the `view_audit_log` row:

```text
| create_financial_account | ✅ | ✅ | ✅ | ❌ |
| import_transactions | ✅ | ✅ | ✅ | ❌ |
```

- [ ] **Step 5: Run to verify pass**

Run: `gofmt -l internal/authz && go test ./internal/authz/ -v`
Expected: `gofmt` prints nothing (run `gofmt -w internal/authz` first if it lists a file); all tests PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/authz docs/MASTER_ARCHITECTURE.md
git commit -m "feat(authz): add ledger write actions"
```

---

### Task 2: Money type and Nigerian amount parser

**Files:**
- Create: `internal/money/money.go`
- Test: `internal/money/money_test.go`

**Interfaces:**
- Produces:
  - `type money.Kobo int64`; `const money.MaxKobo Kobo = 10_000_000_000_000`; `const money.CurrencyNGN = "NGN"`
  - `type money.Money struct { Amount int64 \`json:"amount"\`; Currency string \`json:"currency"\` }`; `func money.NGN(k Kobo) Money`
  - `func money.ParseNGN(raw string) (Kobo, error)` returning `*money.ParseError{Code string}`; codes `CodeEmpty`, `CodeInvalid`, `CodeSign`, `CodeGrouping`, `CodeDecimals`, `CodeExponent`, `CodeRange`
  - `func (k Kobo) Format() string` (`1,250,000.50`, `-500.00`)

- [ ] **Step 1: Write the failing tests**

```go
// internal/money/money_test.go
package money

import (
	"errors"
	"testing"
)

func TestParseNGNAcceptsNigerianForms(t *testing.T) {
	cases := map[string]Kobo{
		"1,250,000.50":      125000050,
		"1250000.5":         125000050,
		"₦1,250,000.50": 125000050,
		"NGN 500":           50000,
		"ngn500.25":         50025,
		"N1,000":            100000,
		"n.50":              50,
		".50":               50,
		"0":                 0,
		"0.00":              0,
		"-0.00":             0,
		"-0":                0,
		"(1,000.00)":        -100000,
		"-₦500.5":      -50050,
		"₦-500.5":      -50050,
		"−500":         -50000,
		"+75":               7500,
		"  12  ":            1200,
		" 12.34 ":  1234,
		"007":               700,
		"100000000000.00":   MaxKobo,
	}
	for in, want := range cases {
		got, err := ParseNGN(in)
		if err != nil || got != want {
			t.Errorf("ParseNGN(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestParseNGNRejectsAmbiguousForms(t *testing.T) {
	cases := map[string]string{
		"":                       CodeEmpty,
		"   ":                    CodeEmpty,
		"abc":                    CodeInvalid,
		"₦":                 CodeInvalid,
		"$5":                     CodeInvalid,
		"USD 5":                  CodeInvalid,
		"5.":                     CodeInvalid,
		"5.5.5":                  CodeInvalid,
		"1 250":                  CodeInvalid,
		"٣":                 CodeInvalid, // Arabic-Indic digit three
		"1e3":                    CodeExponent,
		"1E3":                    CodeExponent,
		"1.5e2":                  CodeExponent,
		"1,25,000.00":            CodeGrouping,
		"1,2500":                 CodeGrouping,
		",500":                   CodeGrouping,
		"1,,000":                 CodeGrouping,
		"1250.505":               CodeDecimals,
		"1,250.500":              CodeDecimals,
		"--5":                    CodeSign,
		"(-5)":                   CodeSign,
		"-₦-5":              CodeSign,
		"1000000000000":          CodeRange,
		"100000000000.01":        CodeRange,
		"92233720368547758.08":   CodeRange,
		"99999999999999999999":   CodeRange,
	}
	for in, wantCode := range cases {
		got, err := ParseNGN(in)
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Code != wantCode || got != 0 {
			t.Errorf("ParseNGN(%q) = %d, %v; want code %s", in, got, err, wantCode)
		}
	}
}

func TestFormatRoundTrips(t *testing.T) {
	values := []Kobo{0, 1, 50, 99, 100, 101, 125000050, -125000050, MaxKobo, -MaxKobo, 999, 1000, 100000}
	for _, v := range values {
		back, err := ParseNGN(v.Format())
		if err != nil || back != v {
			t.Errorf("round trip of %d via %q = %d, %v", v, v.Format(), back, err)
		}
	}
	if got := Kobo(125000050).Format(); got != "1,250,000.50" {
		t.Errorf("Format = %q", got)
	}
	if got := Kobo(-50).Format(); got != "-0.50" {
		t.Errorf("Format = %q", got)
	}
}

func TestParseNGNNeverPanicsAndStaysInRange(t *testing.T) {
	seeds := []string{"", "(", ")", "()", "(((", "-", "+", "₦₦", "N", "NGN", "n", ".", ",", "1,", ",1", "0x10", "\x00", "9,223,372,036,854,775,807", "−−"}
	for _, s := range seeds {
		k, err := ParseNGN(s)
		if err == nil && (k > MaxKobo || k < -MaxKobo) {
			t.Errorf("ParseNGN(%q) = %d is out of range without an error", s, k)
		}
	}
}

func TestNGNMoneyJSONShape(t *testing.T) {
	m := NGN(125000050)
	if m.Amount != 125000050 || m.Currency != "NGN" {
		t.Fatalf("unexpected %+v", m)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/money/ -v`
Expected: FAIL (`undefined: ParseNGN`).

- [ ] **Step 3: Write the implementation**

```go
// internal/money/money.go
// Package money holds the integer-kobo money type and the strict Nigerian amount parser.
// There is no floating point anywhere in this package.
package money

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	CurrencyNGN = "NGN"

	// MaxKobo is the largest single amount accepted: 100 billion naira. It keeps sums of
	// hundreds of thousands of rows far from int64 overflow.
	MaxKobo Kobo = 10_000_000_000_000

	maxWholeDigits = 12 // MaxKobo is 12 naira digits
)

// Kobo is a signed amount in kobo (1/100 naira). Positive is money in, negative is money out.
type Kobo int64

// Money is the API shape for an amount: integer minor units plus the currency code.
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func NGN(k Kobo) Money { return Money{Amount: int64(k), Currency: CurrencyNGN} }

const (
	CodeEmpty    = "empty"
	CodeInvalid  = "invalid_format"
	CodeSign     = "conflicting_signs"
	CodeGrouping = "bad_grouping"
	CodeDecimals = "too_many_decimals"
	CodeExponent = "exponent_not_allowed"
	CodeRange    = "out_of_range"
)

// ParseError carries a stable machine code and never echoes the input.
type ParseError struct{ Code string }

func (e *ParseError) Error() string { return "invalid amount: " + e.Code }

func fail(code string) (Kobo, error) { return 0, &ParseError{Code: code} }

// ParseNGN reads one Nigerian-format amount: optional sign or parentheses, optional naira marker
// (the naira sign, NGN, or N), thousands separators only in strict groups of three, and at most
// two decimals. Exponents, other currencies, other digit scripts and anything ambiguous are errors.
// Negative zero parses to 0; callers decide whether zero is acceptable.
func ParseNGN(raw string) (Kobo, error) {
	s := strings.TrimFunc(raw, isBlank)
	if s == "" {
		return fail(CodeEmpty)
	}
	negative, signed := false, false
	if len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		negative, signed = true, true
		s = strings.TrimFunc(s[1:len(s)-1], isBlank)
	}
	// A sign may come before or after the naira marker, but only once overall.
	for pass := 0; pass < 2; pass++ {
		if rest, minus, ok := cutSign(s); ok {
			if signed {
				return fail(CodeSign)
			}
			negative, signed = minus, true
			s = strings.TrimFunc(rest, isBlank)
		}
		if pass == 0 {
			s = strings.TrimFunc(cutCurrency(s), isBlank)
		}
	}
	if strings.ContainsAny(s, "eE") {
		return fail(CodeExponent)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if hasDot && (frac == "" || !allDigits(frac)) {
		return fail(CodeInvalid)
	}
	if len(frac) > 2 {
		return fail(CodeDecimals)
	}
	digits, code := wholeDigits(whole, hasDot)
	if code != "" {
		return fail(code)
	}
	trimmed := strings.TrimLeft(digits, "0")
	if len(trimmed) > maxWholeDigits {
		return fail(CodeRange)
	}
	var naira uint64
	for i := 0; i < len(trimmed); i++ {
		naira = naira*10 + uint64(trimmed[i]-'0')
	}
	var cents uint64
	switch len(frac) {
	case 1:
		cents = uint64(frac[0]-'0') * 10
	case 2:
		cents = uint64(frac[0]-'0')*10 + uint64(frac[1]-'0')
	}
	total := naira*100 + cents
	if total > uint64(MaxKobo) {
		return fail(CodeRange)
	}
	k := Kobo(total)
	if negative {
		k = -k
	}
	return k, nil
}

// wholeDigits validates the integer part and returns it without separators.
func wholeDigits(whole string, hasDot bool) (string, string) {
	if whole == "" {
		if hasDot {
			return "0", ""
		}
		return "", CodeInvalid
	}
	if !strings.Contains(whole, ",") {
		if !allDigits(whole) {
			return "", CodeInvalid
		}
		return whole, ""
	}
	groups := strings.Split(whole, ",")
	for i, g := range groups {
		if g == "" {
			return "", CodeGrouping
		}
		if !allDigits(g) {
			return "", CodeInvalid
		}
		if (i == 0 && len(g) > 3) || (i > 0 && len(g) != 3) {
			return "", CodeGrouping
		}
	}
	return strings.Join(groups, ""), ""
}

func cutSign(s string) (rest string, minus, ok bool) {
	switch {
	case strings.HasPrefix(s, "-"):
		return s[1:], true, true
	case strings.HasPrefix(s, "+"):
		return s[1:], false, true
	case strings.HasPrefix(s, "−"):
		return s[len("−"):], true, true
	}
	return s, false, false
}

func cutCurrency(s string) string {
	switch {
	case strings.HasPrefix(s, "₦"):
		return s[len("₦"):]
	case len(s) > 3 && strings.EqualFold(s[:3], "NGN"):
		return s[3:]
	case len(s) > 1 && (s[0] == 'N' || s[0] == 'n'):
		rest := strings.TrimFunc(s[1:], isBlank)
		if rest != "" && (rest[0] == '.' || (rest[0] >= '0' && rest[0] <= '9')) {
			return rest
		}
	}
	return s
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isBlank(r rune) bool { return unicode.IsSpace(r) || r == '​' || r == '﻿' }

// Format renders the amount as naira with thousands separators, for example 1,250,000.50.
func (k Kobo) Format() string {
	magnitude := uint64(k)
	sign := ""
	if k < 0 {
		magnitude = uint64(-k)
		sign = "-"
	}
	whole := strconv.FormatUint(magnitude/100, 10)
	var grouped strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(c)
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), magnitude%100)
}
```

- [ ] **Step 4: Run to verify pass**

Run: `gofmt -l internal/money && go vet ./internal/money/ && go test ./internal/money/ -v`
Expected: all PASS. If a table case fails, fix the parser, never the expectation, unless the expectation contradicts the Global Constraints.

- [ ] **Step 5: Commit**

```bash
git add internal/money
git commit -m "feat(money): add kobo type and strict NGN parser"
```

---

### Task 3: Ledger schema

**Files:**
- Create: `migrations/00002_ledger.sql`
- Test: `internal/db/ledger_schema_test.go`

**Interfaces:**
- Consumes: `db.Migrate`, `migratedPool(t)` (package `db`, defined in `internal/db/migrate_test.go`), tables `businesses`, `memberships`.
- Produces: tables `financial_accounts`, `imports`, `transactions` with these guarantees: composite foreign keys keep an account, an import and a transaction in the same business; `UNIQUE (account_id, source, external_id)` is the dedupe constraint; `amount_kobo` is non-zero and bounded; currency is `NGN`.

- [ ] **Step 1: Write the failing schema tests**

```go
// internal/db/ledger_schema_test.go
package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedBusiness(t *testing.T, pool *pgxpool.Pool, ctx context.Context) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedAccount(t *testing.T, pool *pgxpool.Pool, ctx context.Context, businessID, name string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, created_by)
		VALUES ($1, $2, 'bank', gen_random_uuid()) RETURNING id`, businessID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

const insertTxn = `
	INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
	VALUES ($1, $2, 'csv', $3, DATE '2026-01-05', $4, 'POS', 'uncategorized', 'none', 1)`

func TestTransactionDedupeConstraint(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "Main")
	other := seedAccount(t, pool, ctx, biz, "Savings")
	if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:aaa", 5000); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:aaa", 5000); err == nil {
		t.Fatal("the same external id in the same account must be rejected")
	}
	if _, err := pool.Exec(ctx, insertTxn, biz, other, "csv:v1:aaa", 5000); err != nil {
		t.Fatalf("the same external id in another account is a different transaction: %v", err)
	}
}

func TestTransactionCannotCrossBusinesses(t *testing.T) {
	pool, ctx := migratedPool(t)
	bizA, bizB := seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx)
	acctA := seedAccount(t, pool, ctx, bizA, "Main")
	if _, err := pool.Exec(ctx, insertTxn, bizB, acctA, "csv:v1:bbb", 5000); err == nil {
		t.Fatal("a transaction in business B must not reference business A's account")
	}
	var importID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO imports (business_id, account_id, uploaded_by, file_sha256, byte_size, rows_total)
		VALUES ($1, $2, gen_random_uuid(), repeat('a', 64), 10, 1) RETURNING id`, bizA, acctA).Scan(&importID); err != nil {
		t.Fatal(err)
	}
	acctB := seedAccount(t, pool, ctx, bizB, "Main")
	_, err := pool.Exec(ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version, import_id)
		VALUES ($1, $2, 'csv', 'csv:v1:ccc', DATE '2026-01-05', 100, 'x', 'uncategorized', 'none', 1, $3)`, bizB, acctB, importID)
	if err == nil {
		t.Fatal("a transaction must not reference another business's import")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO imports (business_id, account_id, uploaded_by, file_sha256, byte_size)
		VALUES ($1, $2, gen_random_uuid(), repeat('a', 64), 1)`, bizB, acctA); err == nil {
		t.Fatal("an import must not reference another business's account")
	}
}

func TestTransactionAmountAndCurrencyChecks(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "Main")
	for name, amount := range map[string]int64{"zero": 0, "too large": 10_000_000_000_001, "too small": -10_000_000_000_001} {
		if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:"+name, amount); err == nil {
			t.Errorf("amount %s (%d) must be rejected", name, amount)
		}
	}
	for _, amount := range []int64{-10_000_000_000_000, 10_000_000_000_000, -1, 1} {
		if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:ok"+strings.Repeat("x", int(amount%7+7)), amount); err != nil {
			t.Errorf("amount %d must be accepted: %v", amount, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE transactions SET currency = 'USD'`); err == nil {
		t.Error("non-NGN currency must be rejected")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, currency, created_by) VALUES ($1, 'Usd', 'bank', 'USD', gen_random_uuid())`, biz); err == nil {
		t.Error("non-NGN account currency must be rejected")
	}
}

func TestAccountNamesAreUniquePerBusinessIgnoringCaseAndDeletes(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz, other := seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "GTBank Main")
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'gtbank main', 'bank', gen_random_uuid())`, biz); err == nil {
		t.Fatal("a case-insensitive duplicate name must be rejected")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'GTBank Main', 'bank', gen_random_uuid())`, other); err != nil {
		t.Fatalf("the same name in another business is fine: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, acct); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'GTBank Main', 'bank', gen_random_uuid())`, biz); err != nil {
		t.Fatalf("a soft-deleted account frees its name: %v", err)
	}
}

func TestAccountKindAndOpeningBalanceChecks(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	bad := []string{
		`INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'x', 'crypto', gen_random_uuid())`,
		`INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, '', 'bank', gen_random_uuid())`,
		`INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by) VALUES ($1, 'y', 'bank', 10000000000001, gen_random_uuid())`,
	}
	for _, stmt := range bad {
		if _, err := pool.Exec(ctx, stmt, biz); err == nil {
			t.Errorf("must be rejected: %s", stmt)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/db/ -run 'Transaction|Account' -v`
Expected: FAIL (`relation "financial_accounts" does not exist`).

- [ ] **Step 3: Write the migration**

```sql
-- migrations/00002_ledger.sql
-- +goose Up
CREATE TABLE financial_accounts (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id          uuid NOT NULL REFERENCES businesses (id),
    name                 text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    kind                 text NOT NULL CHECK (kind IN ('bank', 'cash', 'wallet')),
    currency             char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    opening_balance_kobo bigint NOT NULL DEFAULT 0
        CHECK (opening_balance_kobo BETWEEN -10000000000000 AND 10000000000000),
    created_by           uuid NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    deleted_at           timestamptz,
    UNIQUE (id, business_id)
);
CREATE UNIQUE INDEX financial_accounts_name_idx
    ON financial_accounts (business_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE imports (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id    uuid NOT NULL,
    account_id     uuid NOT NULL,
    uploaded_by    uuid NOT NULL,
    file_sha256    text NOT NULL CHECK (file_sha256 ~ '^[0-9a-f]{64}$'),
    byte_size      integer NOT NULL CHECK (byte_size >= 0),
    rows_total     integer NOT NULL DEFAULT 0 CHECK (rows_total >= 0),
    rows_inserted  integer NOT NULL DEFAULT 0 CHECK (rows_inserted >= 0),
    rows_duplicate integer NOT NULL DEFAULT 0 CHECK (rows_duplicate >= 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id),
    UNIQUE (id, business_id)
);
CREATE INDEX imports_account_idx ON imports (account_id, created_at DESC);

CREATE TABLE transactions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id         uuid NOT NULL,
    account_id          uuid NOT NULL,
    source              text NOT NULL CHECK (source IN ('csv')),
    external_id         text NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 200),
    posted_on           date NOT NULL CHECK (posted_on >= DATE '2000-01-01'),
    amount_kobo         bigint NOT NULL
        CHECK (amount_kobo <> 0 AND amount_kobo BETWEEN -10000000000000 AND 10000000000000),
    currency            char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    narration           text NOT NULL CHECK (char_length(narration) <= 500),
    category            text NOT NULL CHECK (char_length(category) BETWEEN 1 AND 40),
    category_rule       text NOT NULL CHECK (char_length(category_rule) BETWEEN 1 AND 60),
    categorizer_version integer NOT NULL CHECK (categorizer_version >= 1),
    import_id           uuid,
    created_at          timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id),
    FOREIGN KEY (import_id, business_id) REFERENCES imports (id, business_id),
    UNIQUE (account_id, source, external_id)
);
CREATE INDEX transactions_listing_idx ON transactions (business_id, posted_on DESC, id DESC);
CREATE INDEX transactions_account_idx ON transactions (account_id);

-- +goose Down
DROP TABLE transactions;
DROP TABLE imports;
DROP TABLE financial_accounts;
```

`source` is the roadmap's `provider`; M3 widens the CHECK to add `mono`. `import_id` is nullable because provider-synced rows have no import. The `(id, business_id)` unique keys exist only so the composite foreign keys can force every child row into the same business as its parent.

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/db/ -v`
Expected: all PASS, including the M1 migration tests (`TestMigrateIsRepeatable` now applies two migrations twice).

- [ ] **Step 5: Commit**

```bash
git add migrations internal/db
git commit -m "feat(db): add ledger accounts, imports and transactions"
```

---

### Task 4: CSV dates, text cleanup and dedupe keys

**Files:**
- Create: `internal/ingest/csv/date.go`, `internal/ingest/csv/normalize.go`, `internal/ingest/csv/key.go`
- Test: `internal/ingest/csv/date_test.go`, `internal/ingest/csv/normalize_test.go`, `internal/ingest/csv/key_test.go`

Package name is `csvingest` (the directory is `csv`, per the roadmap, so the name differs from the standard library `encoding/csv`).

**Interfaces:**
- Consumes: `money.Kobo`.
- Produces (package `csvingest`, unexported unless noted):
  - `type parsedDate struct { day time.Time; numeric bool; dayFirstProof bool }`
  - `func parseDate(raw string) (parsedDate, string)`; code `""` on success, else `codeInvalidDate` (`"invalid_date"`) or `codeMonthFirst` (`"date_month_first"`)
  - `func cleanText(s string) string`
  - `type Row struct { Line int; PostedOn time.Time; Amount money.Kobo; Narration, Reference, ExternalID string }` (exported; defined in `key.go` for now, `parse.go` reuses it)
  - `func assignKeys(rows []Row)` sets `ExternalID` as `csv:v1:<64 hex>`

- [ ] **Step 1: Write the failing date tests**

```go
// internal/ingest/csv/date_test.go
package csvingest

import "testing"

func TestParseDateAcceptsNigerianForms(t *testing.T) {
	cases := map[string]string{
		"05/01/2026":          "2026-01-05",
		"5/1/2026":            "2026-01-05",
		"05-01-2026":          "2026-01-05",
		"05.01.2026":          "2026-01-05",
		"13/01/2026":          "2026-01-13",
		"2026-01-05":          "2026-01-05",
		"05 Jan 2026":         "2026-01-05",
		"05-Jan-2026":         "2026-01-05",
		"5 January 2026":      "2026-01-05",
		"05 Sept 2026":        "2026-09-05",
		"05/01/2026 14:32:11": "2026-01-05",
		"05/01/2026 2:30 PM":  "2026-01-05",
		"2026-01-05 09:15:00": "2026-01-05",
		"  05/01/2026  ":      "2026-01-05",
		"29/02/2028":          "2028-02-29",
	}
	for in, want := range cases {
		got, code := parseDate(in)
		if code != "" || got.day.Format("2006-01-02") != want {
			t.Errorf("parseDate(%q) = %v, %q; want %s", in, got.day, code, want)
		}
	}
}

func TestParseDateMonthFirstIsRejected(t *testing.T) {
	for _, in := range []string{"01/13/2026", "12/31/2026", "03-25-2026"} {
		if _, code := parseDate(in); code != codeMonthFirst {
			t.Errorf("parseDate(%q) code = %q, want %s", in, code, codeMonthFirst)
		}
	}
}

func TestParseDateRejectsImpossibleOrAmbiguous(t *testing.T) {
	for _, in := range []string{
		"", "   ", "31/02/2026", "29/02/2026", "00/01/2026", "05/00/2026", "05/13/26",
		"05/01/26", "5/1/2", "2026/01/05", "05/01-2026", "05 Foo 2026", "Jan 5 2026",
		"2026-13-01", "2026-02-30", "05/01/2026Z", "yesterday", "05/01/2026 25:61",
		"٠٥/٠١/٢٠٢٦",
	} {
		if got, code := parseDate(in); code == "" {
			t.Errorf("parseDate(%q) = %v, expected an error", in, got.day)
		}
	}
}

func TestParseDateFlagsDayFirstEvidence(t *testing.T) {
	if d, _ := parseDate("13/01/2026"); !d.numeric || !d.dayFirstProof {
		t.Errorf("13/01/2026 proves day-first, got %+v", d)
	}
	if d, _ := parseDate("05/01/2026"); !d.numeric || d.dayFirstProof {
		t.Errorf("05/01/2026 is numeric but unproven, got %+v", d)
	}
	if d, _ := parseDate("2026-01-05"); d.numeric {
		t.Errorf("ISO dates are unambiguous, got %+v", d)
	}
}
```

- [ ] **Step 2: Write the failing text and key tests**

```go
// internal/ingest/csv/normalize_test.go
package csvingest

import "testing"

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"  POS   WITHDRAWAL  ":                "POS WITHDRAWAL",
		"TRF FROM\nADE OKON\r\nINV 12":        "TRF FROM ADE OKON INV 12",
		"tab\tseparated":                      "tab separated",
		"line sep para":             "line sep para",
		"zero​width":                     "zero width",
		"rlo‮evil‬":                 "rlo evil",
		"isolate⁦x⁩":                "isolate x",
		"bom﻿inside":                     "bom inside",
		"₦ deposit":                      "₦ deposit",
		"":                                    "",
		"=HYPERLINK(\"http://x\",\"c\")":      "=HYPERLINK(\"http://x\",\"c\")",
		"\x07bell\x1b[31m":                    "bell [31m",
	}
	for in, want := range cases {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}
```

```go
// internal/ingest/csv/key_test.go
package csvingest

import (
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestAssignKeysKeepsGenuineRepeats(t *testing.T) {
	rows := []Row{
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
	}
	assignKeys(rows)
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ExternalID] {
			t.Fatalf("two identical rows got the same key %s", r.ExternalID)
		}
		seen[r.ExternalID] = true
	}
	again := []Row{rows[0], rows[1], rows[2]}
	for i := range again {
		again[i].ExternalID = ""
	}
	assignKeys(again)
	for i := range rows {
		if rows[i].ExternalID != again[i].ExternalID {
			t.Fatalf("keys are not deterministic at row %d", i)
		}
	}
}

func TestAssignKeysIgnoresFormatting(t *testing.T) {
	a := []Row{{PostedOn: day("2026-01-05"), Amount: 125000050, Narration: "Pos  Settlement\n0501", Reference: " REF-9 "}}
	b := []Row{{PostedOn: day("2026-01-05"), Amount: 125000050, Narration: "POS SETTLEMENT 0501", Reference: "ref-9"}}
	a[0].Narration, a[0].Reference = cleanText(a[0].Narration), cleanText(a[0].Reference)
	b[0].Narration, b[0].Reference = cleanText(b[0].Narration), cleanText(b[0].Reference)
	assignKeys(a)
	assignKeys(b)
	if a[0].ExternalID != b[0].ExternalID {
		t.Fatalf("case and whitespace must not change the key: %s vs %s", a[0].ExternalID, b[0].ExternalID)
	}
}

func TestAssignKeysDistinguishesDateAmountSignNarrationReference(t *testing.T) {
	base := Row{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "A", Reference: "R"}
	variants := []Row{
		base,
		{PostedOn: day("2026-01-06"), Amount: 5000, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: -5000, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5001, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "B", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "A", Reference: "S"},
	}
	seen := map[string]int{}
	for i := range variants {
		rows := []Row{variants[i]}
		assignKeys(rows)
		if prev, dup := seen[rows[0].ExternalID]; dup {
			t.Errorf("variants %d and %d collide", prev, i)
		}
		seen[rows[0].ExternalID] = i
	}
}

func TestAssignKeysShapeAndPrivacy(t *testing.T) {
	rows := []Row{{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "SECRET NARRATION"}}
	assignKeys(rows)
	id := rows[0].ExternalID
	if !strings.HasPrefix(id, "csv:v1:") || len(id) != len("csv:v1:")+64 {
		t.Fatalf("unexpected key shape %q", id)
	}
	if strings.Contains(strings.ToLower(id), "secret") {
		t.Fatal("the key must not contain the narration")
	}
}

func TestAssignKeysIsOrderIndependentForDistinctRows(t *testing.T) {
	r1 := Row{PostedOn: day("2026-01-05"), Amount: 100, Narration: "A"}
	r2 := Row{PostedOn: day("2026-01-06"), Amount: 200, Narration: "B"}
	x, y := []Row{r1, r2}, []Row{r2, r1}
	assignKeys(x)
	assignKeys(y)
	if x[0].ExternalID != y[1].ExternalID || x[1].ExternalID != y[0].ExternalID {
		t.Fatal("a bank exporting newest-first must produce the same keys")
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/ingest/csv/ -v`
Expected: FAIL (`undefined: parseDate`, `cleanText`, `Row`, `assignKeys`).

- [ ] **Step 4: Write the implementation**

```go
// internal/ingest/csv/date.go
package csvingest

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	codeInvalidDate = "invalid_date"
	codeMonthFirst  = "date_month_first"
)

var (
	isoDate     = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	numericDate = regexp.MustCompile(`^(\d{1,2})([/.\-])(\d{1,2})([/.\-])(\d{4})$`)
	namedDate   = regexp.MustCompile(`^(\d{1,2})[ \-/]([A-Za-z]{3,9})[ \-/,]+(\d{4})$`)
	timeSuffix  = regexp.MustCompile(`(?i)[ T]\d{1,2}:\d{2}(:\d{2})?(\.\d+)?(\s?[ap]m)?$`)

	monthByName = func() map[string]time.Month {
		m := map[string]time.Month{"sept": time.September}
		for month := time.January; month <= time.December; month++ {
			full := strings.ToLower(month.String())
			m[full] = month
			m[full[:3]] = month
		}
		return m
	}()
)

// parsedDate is a calendar day plus how much the format proves about day-first order.
type parsedDate struct {
	day           time.Time // UTC midnight
	numeric       bool      // d/m/y style, where day-first is an assumption
	dayFirstProof bool      // the first number is above 12, so it cannot be a month
}

// parseDate reads DD/MM/YYYY (also - and . separators), YYYY-MM-DD, and DD Mon YYYY, each with an
// optional trailing clock time that is ignored. Two-digit years, time zones and month-first dates are errors.
func parseDate(raw string) (parsedDate, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return parsedDate{}, codeInvalidDate
	}
	s = strings.TrimSpace(timeSuffix.ReplaceAllString(s, ""))
	if m := isoDate.FindStringSubmatch(s); m != nil {
		return buildDate(atoi(m[1]), atoi(m[2]), atoi(m[3]), false, false)
	}
	if m := numericDate.FindStringSubmatch(s); m != nil {
		if m[2] != m[4] {
			return parsedDate{}, codeInvalidDate
		}
		first, second, year := atoi(m[1]), atoi(m[3]), atoi(m[5])
		d, code := buildDate(year, second, first, true, first > 12)
		if code != "" && second > 12 && first <= 12 {
			return parsedDate{}, codeMonthFirst
		}
		return d, code
	}
	if m := namedDate.FindStringSubmatch(s); m != nil {
		month, ok := monthByName[strings.ToLower(m[2])]
		if !ok {
			return parsedDate{}, codeInvalidDate
		}
		return buildDate(atoi(m[3]), int(month), atoi(m[1]), false, false)
	}
	return parsedDate{}, codeInvalidDate
}

func buildDate(year, month, dayOfMonth int, numeric, proof bool) (parsedDate, string) {
	t := time.Date(year, time.Month(month), dayOfMonth, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != dayOfMonth {
		return parsedDate{}, codeInvalidDate
	}
	return parsedDate{day: t, numeric: numeric, dayFirstProof: proof}, ""
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s) // the regular expressions above only pass short digit strings
	return n
}
```

```go
// internal/ingest/csv/normalize.go
package csvingest

import (
	"strings"
	"unicode"
)

// cleanText turns control characters, line and paragraph separators, zero-width characters and
// bidirectional formatting characters into spaces, collapses runs of whitespace and trims. It keeps
// everything else verbatim (including a leading "=" or "@"): see the formula-injection decision.
func cleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if isStripped(r) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func isStripped(r rune) bool {
	return unicode.IsControl(r) ||
		r == ' ' || r == ' ' || r == '﻿' ||
		(r >= '​' && r <= '‏') ||
		(r >= '‪' && r <= '‮') ||
		(r >= '⁦' && r <= '⁩')
}
```

```go
// internal/ingest/csv/key.go
package csvingest

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const keyVersion = "v1"

// Row is one validated statement line. Reference is used only for the dedupe key and is not stored.
type Row struct {
	Line       int
	PostedOn   time.Time
	Amount     money.Kobo
	Narration  string
	Reference  string
	ExternalID string
}

// assignKeys sets each row's ExternalID. Two rows share a key only if date, signed amount,
// lower-cased narration and lower-cased reference match AND they are the same occurrence number
// among identical rows in this file, so genuine repeats survive and a re-import reproduces the keys.
// Changing the tuple or its normalisation requires a new keyVersion, because old keys would stop matching.
func assignKeys(rows []Row) {
	seen := make(map[string]int, len(rows))
	for i := range rows {
		tuple := strings.Join([]string{
			keyVersion,
			rows[i].PostedOn.Format("2006-01-02"),
			strconv.FormatInt(int64(rows[i].Amount), 10),
			strings.ToLower(rows[i].Narration),
			strings.ToLower(rows[i].Reference),
		}, "\x1f")
		seen[tuple]++
		sum := sha256.Sum256([]byte(tuple + "\x1f" + strconv.Itoa(seen[tuple])))
		rows[i].ExternalID = "csv:" + keyVersion + ":" + hex.EncodeToString(sum[:])
	}
}
```

- [ ] **Step 5: Run to verify pass**

Run: `gofmt -l internal/ingest && go vet ./internal/ingest/... && go test ./internal/ingest/csv/ -v`
Expected: all PASS. (`TestAssignKeysIgnoresFormatting` normalises with `cleanText` first, which is exactly what the parser does before keying.)

- [ ] **Step 6: Commit**

```bash
git add internal/ingest
git commit -m "feat(ingest): add csv dates, text cleanup and dedupe keys"
```

---

### Task 5: CSV parser with limits and row-level errors

**Files:**
- Create: `internal/ingest/csv/header.go`, `internal/ingest/csv/parse.go`, `internal/ingest/csv/testdata/gtb_style.csv`, `internal/ingest/csv/testdata/naira_single_amount.csv`, `internal/ingest/csv/testdata/messy_narrations.csv`
- Test: `internal/ingest/csv/parse_test.go`, `internal/ingest/csv/hostile_test.go`, `internal/ingest/csv/golden_test.go`

**Interfaces:**
- Consumes: `money.ParseNGN`, `money.Kobo`, `parseDate`, `cleanText`, `assignKeys`, `Row`.
- Produces (exported):
  - `const MaxFileBytes = 5 << 20`
  - `type Limits struct { MaxBytes, MaxRows, MaxRecordBytes, MaxColumns, MaxErrors int }`; `func DefaultLimits() Limits` (5 MiB, 10,000, 8192, 50, 100)
  - `type RowError struct { Line int; Column, Code, Detail, Message, Value string }` (JSON tags `line`, `column`, `code`, `detail`, `message`, `value`, the last three `omitempty` except `message`); `Line == 0` means the whole file
  - `type Result struct { Rows []Row; Errors []RowError; Truncated, NumericDates, DayFirstProven bool }`; `func (r Result) OK() bool` (no errors and at least one row)
  - `func Parse(data []byte, today time.Time, lim Limits) Result`
- Error codes (strings, stable): file level `empty_file`, `too_large`, `unsupported_encoding`, `binary_file`, `not_utf8`, `wrong_delimiter`, `malformed_csv`, `missing_header`, `duplicate_header`, `ambiguous_amount_columns`, `too_many_columns`, `too_many_rows`, `no_data_rows`; row level `column_count`, `row_too_long`, `invalid_date`, `date_month_first`, `date_out_of_range`, `invalid_amount` (detail is a `money` code), `zero_amount`, `both_debit_and_credit`, `negative_in_split_column`, `narration_too_long`.

- [ ] **Step 1: Create the fixtures**

`internal/ingest/csv/testdata/gtb_style.csv` (LF line endings):

```text
Trans Date,Value Date,Narration,Debit,Credit,Balance
05/01/2026,05/01/2026,POS SETTLEMENT 0501 TERMINAL 2044,0.00,"1,250,000.50","3,450,000.50"
06/01/2026,06/01/2026,NIP TRANSFER TO ADE STAFF SALARY JAN,"450,000.00",0.00,"3,000,000.50"
07/01/2026,07/01/2026,MTN AIRTIME 08031234567,500.00,,"2,999,500.50"
13/01/2026,13/01/2026,NEPA PREPAID TOKEN 4521-8890,12500.5,,"2,987,000.00"
```

`internal/ingest/csv/testdata/naira_single_amount.csv`:

```text
Date,Description,Amount
2026-01-05,Sales ₦ deposit,"₦1,250,000.50"
"05 Jan 2026",Transfer from Chidi,"₦20,000.00"
05-Jan-2026,"Supplier payment, Bola Ventures","(₦75,000.00)"
2026-01-06 09:15:00,POS   WITHDRAWAL   ,-₦5000
```

`internal/ingest/csv/testdata/messy_narrations.csv`:

```text
Date,Details,Money In,Money Out
10/01/2026,"TRF FROM
ADE OKON/INV 0012",100.00,
11/01/2026,"=HYPERLINK(""http://evil.example"",""click"")",,250.00
12/01/2026,"Quote ""inside"" narration",,15.75
```

These are synthetic shapes, not real bank exports (Owner Decision 6).

- [ ] **Step 2: Write the failing parser tests**

```go
// internal/ingest/csv/parse_test.go
package csvingest

import (
	"strings"
	"testing"
	"time"
)

var testToday = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

func csvOf(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

func parse(data []byte) Result { return Parse(data, testToday, DefaultLimits()) }

func hasCode(res Result, code string) bool {
	for _, e := range res.Errors {
		if e.Code == code {
			return true
		}
	}
	return false
}

func hasDetail(res Result, code, detail string) bool {
	for _, e := range res.Errors {
		if e.Code == code && e.Detail == detail {
			return true
		}
	}
	return false
}

func TestParseSplitColumnsHappyPath(t *testing.T) {
	res := parse(csvOf(
		"Date,Narration,Debit,Credit",
		"05/01/2026,Sales,0.00,\"1,250,000.50\"",
		"06/01/2026,Rent,\"450,000.00\",",
	))
	if !res.OK() || len(res.Rows) != 2 {
		t.Fatalf("not ok: %+v", res.Errors)
	}
	if res.Rows[0].Amount != 125000050 || res.Rows[1].Amount != -45000000 {
		t.Fatalf("amounts %d %d", res.Rows[0].Amount, res.Rows[1].Amount)
	}
	if res.Rows[0].ExternalID == "" || res.Rows[0].Line != 2 || res.Rows[1].Line != 3 {
		t.Fatalf("lines or keys wrong: %+v", res.Rows)
	}
}

func TestSplitColumnsRequireExactlyOneAmount(t *testing.T) {
	res := parse(csvOf(
		"Date,Narration,Debit,Credit",
		"05/01/2026,both,100.00,200.00",
		"05/01/2026,neither,0.00,0.00",
		"05/01/2026,blanks,,",
		"05/01/2026,negative debit,-100.00,",
		"05/01/2026,negative credit,,-5.00",
		"05/01/2026,fine,0.00,5.00",
	))
	if res.OK() {
		t.Fatal("a file with bad rows must not be OK")
	}
	for _, code := range []string{"both_debit_and_credit", "zero_amount", "negative_in_split_column"} {
		if !hasCode(res, code) {
			t.Errorf("missing %s in %+v", code, res.Errors)
		}
	}
	if len(res.Errors) != 5 {
		t.Errorf("want 5 row errors (one per bad row), got %d: %+v", len(res.Errors), res.Errors)
	}
	for _, e := range res.Errors {
		if e.Line < 2 || e.Line > 6 {
			t.Errorf("row error with a bad line number: %+v", e)
		}
	}
}

func TestSingleAmountColumnIsSigned(t *testing.T) {
	res := parse(csvOf("Date,Description,Amount", "05/01/2026,in,\"1,000.00\"", "05/01/2026,out,(250.50)", "05/01/2026,out2,-₦5"))
	if !res.OK() || res.Rows[0].Amount != 100000 || res.Rows[1].Amount != -25050 || res.Rows[2].Amount != -500 {
		t.Fatalf("%+v %+v", res.Rows, res.Errors)
	}
}

func TestHeaderAliasesAndPriority(t *testing.T) {
	res := parse(csvOf(
		"Value Date,Transaction Date,Transaction Details,Debit (NGN),Credit (NGN),Running Balance,Ref. No",
		"09/01/2026,05/01/2026,Sales,,500.00,9999.00,R1",
	))
	if !res.OK() || res.Rows[0].PostedOn.Format("2006-01-02") != "2026-01-05" {
		t.Fatalf("Transaction Date must win over Value Date: %+v %+v", res.Rows, res.Errors)
	}
	if res.Rows[0].Reference != "R1" {
		t.Fatalf("reference not read: %+v", res.Rows[0])
	}
}

func TestHeaderProblemsAreFileLevel(t *testing.T) {
	cases := map[string]struct {
		data []byte
		code string
	}{
		"duplicate header":    {csvOf("Date,Date,Narration,Amount", "05/01/2026,05/01/2026,x,5"), "duplicate_header"},
		"missing narration":   {csvOf("Date,Amount", "05/01/2026,5"), "missing_header"},
		"missing date":        {csvOf("Narration,Amount", "x,5"), "missing_header"},
		"missing amount":      {csvOf("Date,Narration", "05/01/2026,x"), "missing_header"},
		"debit without credit": {csvOf("Date,Narration,Debit", "05/01/2026,x,5"), "missing_header"},
		"ambiguous amounts":   {csvOf("Date,Narration,Amount,Debit,Credit", "05/01/2026,x,5,,"), "ambiguous_amount_columns"},
		"header only":         {csvOf("Date,Narration,Amount"), "no_data_rows"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			res := parse(tc.data)
			if res.OK() || !hasCode(res, tc.code) {
				t.Fatalf("want %s, got %+v", tc.code, res.Errors)
			}
			for _, e := range res.Errors {
				if e.Line > 1 {
					t.Errorf("header problems belong to the header line: %+v", e)
				}
			}
		})
	}
}

func TestRowErrorsCarryLineColumnCodeAndShortValue(t *testing.T) {
	long := strings.Repeat("9", 80)
	res := parse(csvOf("Date,Narration,Amount", "05/01/2026,ok,5", "31/02/2026,bad date,5", "05/01/2026,bad amount,"+long))
	if len(res.Errors) != 2 {
		t.Fatalf("%+v", res.Errors)
	}
	if e := res.Errors[0]; e.Line != 3 || e.Column != "date" || e.Code != "invalid_date" || e.Message == "" {
		t.Errorf("first error %+v", e)
	}
	if e := res.Errors[1]; e.Line != 4 || e.Column != "amount" || e.Code != "invalid_amount" || e.Detail != "out_of_range" || len([]rune(e.Value)) > 40 {
		t.Errorf("second error %+v", e)
	}
}

func TestDateRules(t *testing.T) {
	res := parse(csvOf("Date,Narration,Amount",
		"01/13/2026,month first,5",
		"05/01/1999,too old,5",
		"03/02/2026,future,5",
		"05/01/26,two digit year,5",
	))
	for _, code := range []string{"date_month_first", "date_out_of_range", "invalid_date"} {
		if !hasCode(res, code) {
			t.Errorf("missing %s: %+v", code, res.Errors)
		}
	}
	ok := parse(csvOf("Date,Narration,Amount", "02/02/2026,tomorrow is allowed,5"))
	if !ok.OK() {
		t.Errorf("today plus one day is allowed for timezone slack: %+v", ok.Errors)
	}
}

func TestDateOrderEvidence(t *testing.T) {
	proven := parse(csvOf("Date,Narration,Amount", "13/01/2026,a,5", "05/01/2026,b,5"))
	if !proven.OK() || !proven.NumericDates || !proven.DayFirstProven {
		t.Fatalf("a day above 12 proves day-first: %+v", proven)
	}
	unproven := parse(csvOf("Date,Narration,Amount", "05/01/2026,a,5", "06/01/2026,b,5"))
	if !unproven.OK() || !unproven.NumericDates || unproven.DayFirstProven {
		t.Fatalf("ambiguous dates must be reported as unproven: %+v", unproven)
	}
	iso := parse(csvOf("Date,Narration,Amount", "2026-01-05,a,5"))
	if iso.NumericDates {
		t.Fatalf("ISO dates are unambiguous: %+v", iso)
	}
}

func TestFormulaLookingNarrationIsStoredVerbatim(t *testing.T) {
	res := parse(csvOf("Date,Narration,Amount", "05/01/2026,\"=HYPERLINK(\"\"http://x\"\",\"\"c\"\")\",5", "05/01/2026,@SUM(A1),5", "05/01/2026,+cmd,5"))
	if !res.OK() {
		t.Fatalf("%+v", res.Errors)
	}
	if res.Rows[0].Narration != `=HYPERLINK("http://x","c")` || res.Rows[1].Narration != "@SUM(A1)" || res.Rows[2].Narration != "+cmd" {
		t.Fatalf("narrations were altered: %+v", res.Rows)
	}
}

func TestNarrationSanitisationAndLimit(t *testing.T) {
	res := parse(csvOf("Date,Narration,Amount", "05/01/2026,\"a‮b​c\",5"))
	if !res.OK() || res.Rows[0].Narration != "a b c" {
		t.Fatalf("%+v %+v", res.Rows, res.Errors)
	}
	long := parse(csvOf("Date,Narration,Amount", "05/01/2026,"+strings.Repeat("x", 501)+",5"))
	if !hasCode(long, "narration_too_long") {
		t.Fatalf("501 characters must be rejected, not truncated: %+v", long.Errors)
	}
	exact := parse(csvOf("Date,Narration,Amount", "05/01/2026,"+strings.Repeat("x", 500)+",5"))
	if !exact.OK() {
		t.Fatalf("500 characters is allowed: %+v", exact.Errors)
	}
}

func TestErrorListIsCappedAndMarkedTruncated(t *testing.T) {
	lines := []string{"Date,Narration,Amount"}
	for i := 0; i < 150; i++ {
		lines = append(lines, "99/99/2026,bad,5")
	}
	res := parse(csvOf(lines...))
	if len(res.Errors) != 100 || !res.Truncated || res.OK() {
		t.Fatalf("errors=%d truncated=%v", len(res.Errors), res.Truncated)
	}
}

func TestBlankRowsAreIgnored(t *testing.T) {
	res := parse([]byte("Date,Narration,Amount\n05/01/2026,a,5\n,,\n\n   ,  ,  \n06/01/2026,b,6\n"))
	if !res.OK() || len(res.Rows) != 2 {
		t.Fatalf("%+v %+v", res.Rows, res.Errors)
	}
}
```

- [ ] **Step 3: Write the failing hostile-input and golden tests**

```go
// internal/ingest/csv/hostile_test.go
package csvingest

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestHostileInputsAreRejectedNeverMisread(t *testing.T) {
	ok := "Date,Narration,Amount\n05/01/2026,x,5\n"
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"empty", nil, "empty_file"},
		{"whitespace only", []byte(" \n\r\n\t"), "empty_file"},
		{"utf16 le bom", append([]byte{0xFF, 0xFE}, []byte("D\x00a\x00t\x00e\x00")...), "unsupported_encoding"},
		{"utf16 be bom", append([]byte{0xFE, 0xFF}, []byte("\x00D\x00a")...), "unsupported_encoding"},
		{"nul bytes", []byte("Date,Narration,Amount\n05/01/2026,a\x00b,5\n"), "binary_file"},
		{"latin1 bytes", []byte("Date,Narration,Amount\n05/01/2026,caf\xe9,5\n"), "not_utf8"},
		{"semicolon delimiter", []byte("Date;Narration;Amount\n05/01/2026;x;5\n"), "wrong_delimiter"},
		{"tab delimiter", []byte("Date\tNarration\tAmount\n05/01/2026\tx\t5\n"), "wrong_delimiter"},
		{"pipe delimiter", []byte("Date|Narration|Amount\n05/01/2026|x|5\n"), "wrong_delimiter"},
		{"bare quote", []byte("Date,Narration,Amount\n05/01/2026,a\"b,5\n"), "malformed_csv"},
		{"unterminated quote", []byte("Date,Narration,Amount\n05/01/2026,\"never closed,5\n"), "malformed_csv"},
		{"ragged short row", []byte(ok + "05/01/2026,x\n"), "column_count"},
		{"ragged long row", []byte(ok + "05/01/2026,x,5,extra\n"), "column_count"},
		{"negative zero", []byte("Date,Narration,Amount\n05/01/2026,x,-0.00\n"), "zero_amount"},
		{"zero", []byte("Date,Narration,Amount\n05/01/2026,x,0\n"), "zero_amount"},
		{"exponent", []byte("Date,Narration,Amount\n05/01/2026,x,1e3\n"), "invalid_amount"},
		{"overflow int64", []byte("Date,Narration,Amount\n05/01/2026,x,92233720368547758080\n"), "invalid_amount"},
		{"just above max", []byte("Date,Narration,Amount\n05/01/2026,x,100000000000.01\n"), "invalid_amount"},
		{"three decimals", []byte("Date,Narration,Amount\n05/01/2026,x,1250.505\n"), "invalid_amount"},
		{"indian grouping", []byte("Date,Narration,Amount\n05/01/2026,x,\"1,25,000.00\"\n"), "invalid_amount"},
		{"dollar sign", []byte("Date,Narration,Amount\n05/01/2026,x,$5.00\n"), "invalid_amount"},
		{"text amount", []byte("Date,Narration,Amount\n05/01/2026,x,five\n"), "invalid_amount"},
		{"footer total row", []byte(ok + "Total,,1234.00\n"), "invalid_date"},
		{"huge single row", []byte("Date,Narration,Amount\n05/01/2026," + strings.Repeat("A", 20_000) + ",5\n"), "row_too_long"},
		{"huge header", []byte(strings.Repeat("H", 20_000) + "\n05/01/2026,x,5\n"), "row_too_long"},
		{"too many columns", []byte(strings.Repeat("c,", 60) + "c\n" + strings.Repeat("1,", 60) + "1\n"), "too_many_columns"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := parse(tc.data)
			if res.OK() {
				t.Fatalf("hostile input was accepted: %+v", res.Rows)
			}
			if !hasCode(res, tc.code) {
				t.Fatalf("want code %s, got %+v", tc.code, res.Errors)
			}
			if len(res.Rows) != 0 && len(res.Errors) == 0 {
				t.Fatal("rows returned without errors for a hostile file")
			}
		})
	}
}

func TestMoneyDetailsAreSpecific(t *testing.T) {
	cases := map[string]string{
		"1e3":                  "exponent_not_allowed",
		"92233720368547758080": "out_of_range",
		"1250.505":             "too_many_decimals",
		"\"1,25,000.00\"":      "bad_grouping",
		"$5.00":                "invalid_format",
	}
	for amount, detail := range cases {
		res := parse([]byte("Date,Narration,Amount\n05/01/2026,x," + amount + "\n"))
		if !hasDetail(res, "invalid_amount", detail) {
			t.Errorf("amount %s: want detail %s, got %+v", amount, detail, res.Errors)
		}
	}
}

func TestOversizedFileAndRowCountLimits(t *testing.T) {
	small := DefaultLimits()
	small.MaxBytes = 100
	if res := Parse(bytes.Repeat([]byte("a"), 101), testToday, small); !hasCode(res, "too_large") {
		t.Errorf("101 bytes with a 100 byte limit: %+v", res.Errors)
	}
	var b strings.Builder
	b.WriteString("Date,Narration,Amount\n")
	for i := 0; i < 10_001; i++ {
		b.WriteString("05/01/2026,x,5\n")
	}
	res := parse([]byte(b.String()))
	if res.OK() || !hasCode(res, "too_many_rows") {
		t.Fatalf("10,001 rows must be rejected: %d errors", len(res.Errors))
	}
	exact := strings.Replace(b.String(), "05/01/2026,x,5\n", "", 1)
	if res := parse([]byte(exact)); !res.OK() || len(res.Rows) != 10_000 {
		t.Fatalf("exactly 10,000 rows is allowed: %+v", res.Errors)
	}
}

func TestBOMAndLineEndingsDoNotChangeTheResult(t *testing.T) {
	lf := []byte("Date,Narration,Debit,Credit\n05/01/2026,Sales,0.00,\"1,000.00\"\n06/01/2026,\"Multi\nline\",50.00,\n")
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	bom := append([]byte{0xEF, 0xBB, 0xBF}, lf...)
	want := parse(lf)
	if !want.OK() || want.Rows[1].Narration != "Multi line" {
		t.Fatalf("%+v %+v", want.Rows, want.Errors)
	}
	for name, data := range map[string][]byte{"crlf": crlf, "bom": bom, "bom+crlf": append([]byte{0xEF, 0xBB, 0xBF}, crlf...)} {
		got := parse(data)
		if !got.OK() || len(got.Rows) != len(want.Rows) {
			t.Fatalf("%s: %+v", name, got.Errors)
		}
		for i := range want.Rows {
			if got.Rows[i].ExternalID != want.Rows[i].ExternalID || got.Rows[i].Amount != want.Rows[i].Amount {
				t.Errorf("%s: row %d differs", name, i)
			}
		}
	}
}

func TestRandomGarbageNeverPanicsOrParses(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		data := make([]byte, 1+rng.Intn(4096))
		rng.Read(data)
		if res := parse(data); res.OK() {
			t.Fatalf("iteration %d: random bytes parsed as a statement", i)
		}
	}
	for i := 0; i < 200; i++ {
		// Printable noise with CSV punctuation: still never a panic, and any OK result must be internally consistent.
		var b strings.Builder
		for j := 0; j < 300; j++ {
			b.WriteString(fmt.Sprintf("%c", ",\n\"0123456789/-.DateNarrationAmount ()"[rng.Intn(36)]))
		}
		res := parse([]byte(b.String()))
		if res.OK() && len(res.Rows) == 0 {
			t.Fatal("OK result with no rows")
		}
	}
}
```

```go
// internal/ingest/csv/golden_test.go
package csvingest

import (
	"os"
	"testing"
)

type wantRow struct {
	day       string
	amount    int64
	narration string
}

func checkFixture(t *testing.T, file string, want []wantRow) Result {
	t.Helper()
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	res := parse(data)
	if !res.OK() {
		t.Fatalf("%s: %+v", file, res.Errors)
	}
	if len(res.Rows) != len(want) {
		t.Fatalf("%s: %d rows, want %d", file, len(res.Rows), len(want))
	}
	for i, w := range want {
		got := res.Rows[i]
		if got.PostedOn.Format("2006-01-02") != w.day || int64(got.Amount) != w.amount || got.Narration != w.narration {
			t.Errorf("%s row %d = %s %d %q; want %s %d %q", file, i, got.PostedOn.Format("2006-01-02"), got.Amount, got.Narration, w.day, w.amount, w.narration)
		}
	}
	return res
}

func TestGoldenGTBStyle(t *testing.T) {
	res := checkFixture(t, "gtb_style.csv", []wantRow{
		{"2026-01-05", 125000050, "POS SETTLEMENT 0501 TERMINAL 2044"},
		{"2026-01-06", -45000000, "NIP TRANSFER TO ADE STAFF SALARY JAN"},
		{"2026-01-07", -50000, "MTN AIRTIME 08031234567"},
		{"2026-01-13", -1250050, "NEPA PREPAID TOKEN 4521-8890"},
	})
	if !res.DayFirstProven {
		t.Error("13/01/2026 proves day-first order")
	}
}

func TestGoldenNairaSingleAmount(t *testing.T) {
	checkFixture(t, "naira_single_amount.csv", []wantRow{
		{"2026-01-05", 125000050, "Sales ₦ deposit"},
		{"2026-01-05", 2000000, "Transfer from Chidi"},
		{"2026-01-05", -7500000, "Supplier payment, Bola Ventures"},
		{"2026-01-06", -500000, "POS WITHDRAWAL"},
	})
}

func TestGoldenMessyNarrations(t *testing.T) {
	checkFixture(t, "messy_narrations.csv", []wantRow{
		{"2026-01-10", 10000, "TRF FROM ADE OKON/INV 0012"},
		{"2026-01-11", -25000, `=HYPERLINK("http://evil.example","click")`},
		{"2026-01-12", -1575, `Quote "inside" narration`},
	})
}
```

- [ ] **Step 4: Run to verify failure**

Run: `go test ./internal/ingest/csv/ -v`
Expected: FAIL (`undefined: Parse`, `DefaultLimits`, `Result`, `Limits`).

- [ ] **Step 5: Write the header resolver**

```go
// internal/ingest/csv/header.go
package csvingest

import (
	"regexp"
	"strings"
)

// Aliases are ordered by priority: when a file has several columns for one meaning (for example
// "Trans Date" and "Value Date"), the earliest alias in the list wins and the others are ignored.
// Unknown columns (balance, branch, channel) are ignored. These names are guesses at Nigerian bank
// exports and must be checked against real samples (Owner Decision 6).
var aliasOrder = map[string][]string{
	"date":      {"transaction date", "trans date", "txn date", "posted date", "posting date", "date", "value date"},
	"narration": {"narration", "description", "transaction details", "transaction description", "details", "remarks", "particulars"},
	"reference": {"reference", "transaction reference", "reference number", "ref no", "ref", "txn ref", "trans ref"},
	"amount":    {"amount", "transaction amount"},
	"debit":     {"debit", "debits", "debit amount", "withdrawal", "withdrawals", "money out", "paid out", "dr"},
	"credit":    {"credit", "credits", "credit amount", "deposit", "deposits", "money in", "paid in", "cr"},
}

type alias struct {
	canonical string
	priority  int
}

var aliasIndex = func() map[string]alias {
	m := map[string]alias{}
	for canonical, names := range aliasOrder {
		for priority, name := range names {
			m[name] = alias{canonical: canonical, priority: priority}
		}
	}
	return m
}()

var headerNoise = regexp.MustCompile(`\([^)]*\)|[^a-z0-9 ]+`)

// normHeader lower-cases, drops parenthesised units such as "(NGN)", punctuation and the naira sign,
// and collapses spaces: "Debit (NGN)" and "Ref. No" become "debit" and "ref no".
func normHeader(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "₦", ""))
	s = headerNoise.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

type columns struct{ date, narration, reference, amount, debit, credit int }

func (c *columns) set(canonical string, index int) {
	switch canonical {
	case "date":
		c.date = index
	case "narration":
		c.narration = index
	case "reference":
		c.reference = index
	case "amount":
		c.amount = index
	case "debit":
		c.debit = index
	case "credit":
		c.credit = index
	}
}

// resolveColumns maps the header to column indexes or returns file-level errors on line 1.
func resolveColumns(header []string) (columns, []RowError) {
	cols := columns{-1, -1, -1, -1, -1, -1}
	seen := map[string]bool{}
	chosen := map[string]int{}
	var errs []RowError
	for i, cell := range header {
		name := normHeader(cell)
		a, known := aliasIndex[name]
		if !known {
			continue
		}
		if seen[name] {
			errs = append(errs, fileError(1, "duplicate_header", a.canonical))
			continue
		}
		seen[name] = true
		if best, ok := chosen[a.canonical]; ok && best <= a.priority {
			continue
		}
		chosen[a.canonical] = a.priority
		cols.set(a.canonical, i)
	}
	if len(errs) > 0 {
		return cols, errs
	}
	var missing []string
	if cols.date < 0 {
		missing = append(missing, "date")
	}
	if cols.narration < 0 {
		missing = append(missing, "narration")
	}
	hasSplit := cols.debit >= 0 && cols.credit >= 0
	switch {
	case cols.amount >= 0 && (cols.debit >= 0 || cols.credit >= 0):
		return cols, []RowError{fileError(1, "ambiguous_amount_columns", "")}
	case cols.amount < 0 && !hasSplit:
		missing = append(missing, "amount, or both debit and credit")
	}
	if len(missing) > 0 {
		return cols, []RowError{fileError(1, "missing_header", strings.Join(missing, "; "))}
	}
	return cols, nil
}
```

- [ ] **Step 6: Write the parser**

```go
// internal/ingest/csv/parse.go
// Package csvingest turns a bank-statement CSV into validated rows or row-level errors.
// It never touches the database and never guesses: anything ambiguous is an error.
package csvingest

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	MaxFileBytes      = 5 << 20
	maxNarrationRunes = 500
	maxValueRunes     = 40
	earliestYear      = 2000
)

type Limits struct {
	MaxBytes       int
	MaxRows        int
	MaxRecordBytes int
	MaxColumns     int
	MaxErrors      int
}

func DefaultLimits() Limits {
	return Limits{MaxBytes: MaxFileBytes, MaxRows: 10_000, MaxRecordBytes: 8 << 10, MaxColumns: 50, MaxErrors: 100}
}

// RowError describes one problem. Line is 1-based in the uploaded file; 0 means the whole file.
// Message is fixed text per code; Value is a short, cleaned excerpt of the offending cell.
type RowError struct {
	Line    int    `json:"line"`
	Column  string `json:"column,omitempty"`
	Code    string `json:"code"`
	Detail  string `json:"detail,omitempty"`
	Message string `json:"message"`
	Value   string `json:"value,omitempty"`
}

type Result struct {
	Rows           []Row
	Errors         []RowError
	Truncated      bool // parsing stopped early because MaxErrors was reached
	NumericDates   bool // at least one d/m/y date was read
	DayFirstProven bool // at least one d/m/y date had a first number above 12
}

// OK is true only when the file produced at least one row and no errors.
func (r Result) OK() bool { return len(r.Errors) == 0 && len(r.Rows) > 0 }

var messages = map[string]string{
	"empty_file":               "The file is empty.",
	"too_large":                "The file is larger than 5 MiB.",
	"unsupported_encoding":     "The file is UTF-16. Save it as CSV UTF-8 and try again.",
	"binary_file":              "The file is not a text CSV.",
	"not_utf8":                 "The file is not UTF-8. Save it as CSV UTF-8 and try again.",
	"wrong_delimiter":          "Columns must be separated by commas.",
	"malformed_csv":            "The file has a quoting error near this line.",
	"missing_header":           "A required column is missing from the header row.",
	"duplicate_header":         "The same column name appears twice in the header row.",
	"ambiguous_amount_columns": "Use either one Amount column or Debit and Credit columns, not both.",
	"too_many_columns":         "The file has more than 50 columns.",
	"too_many_rows":            "The file has more than 10,000 rows. Split it and import each part.",
	"no_data_rows":             "The file has a header but no transactions.",
	"column_count":             "This row has a different number of columns than the header.",
	"row_too_long":             "This row is longer than 8 KiB.",
	"invalid_date":             "The date is not a real date in DD/MM/YYYY, YYYY-MM-DD or DD Mon YYYY form.",
	"date_month_first":         "This date looks like MM/DD/YYYY. Export dates as DD/MM/YYYY.",
	"date_out_of_range":        "The date is before 2000 or in the future.",
	"invalid_amount":           "The amount is not a valid naira amount.",
	"zero_amount":              "The amount is zero.",
	"both_debit_and_credit":    "Both Debit and Credit have an amount on this row.",
	"negative_in_split_column": "Debit and Credit amounts must not be negative.",
	"narration_too_long":       "The narration is longer than 500 characters.",
}

func fileError(line int, code, detail string) RowError {
	return RowError{Line: line, Code: code, Detail: detail, Message: messages[code]}
}

type parser struct {
	lim   Limits
	today time.Time
	res   Result
	total int
}

// Parse validates and reads a whole statement. data must already be size-capped by the caller
// (the HTTP layer enforces 5 MiB); Parse re-checks defensively.
func Parse(data []byte, today time.Time, lim Limits) Result {
	p := &parser{lim: lim, today: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)}
	p.run(data)
	if len(p.res.Errors) > 0 {
		p.res.Rows = nil
	}
	return p.res
}

// add records an error and reports whether parsing may continue.
func (p *parser) add(e RowError) bool {
	if len(p.res.Errors) >= p.lim.MaxErrors {
		p.res.Truncated = true
		return false
	}
	p.res.Errors = append(p.res.Errors, e)
	if len(p.res.Errors) >= p.lim.MaxErrors {
		p.res.Truncated = true
		return false
	}
	return true
}

func (p *parser) run(data []byte) {
	switch {
	case len(data) > p.lim.MaxBytes:
		p.add(fileError(0, "too_large", ""))
		return
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		p.add(fileError(0, "unsupported_encoding", ""))
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	switch {
	case bytes.IndexByte(data, 0) >= 0:
		p.add(fileError(0, "binary_file", ""))
		return
	case !utf8.Valid(data):
		p.add(fileError(0, "not_utf8", ""))
		return
	case len(bytes.TrimSpace(data)) == 0:
		p.add(fileError(0, "empty_file", ""))
		return
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	header, line, size, err := p.next(r)
	if err != nil {
		p.readError(err)
		return
	}
	switch {
	case size > int64(p.lim.MaxRecordBytes):
		p.add(fileError(line, "row_too_long", ""))
		return
	case len(header) == 1 && strings.ContainsAny(header[0], ";\t|"):
		p.add(fileError(line, "wrong_delimiter", ""))
		return
	case len(header) > p.lim.MaxColumns:
		p.add(fileError(line, "too_many_columns", ""))
		return
	}
	cols, errs := resolveColumns(header)
	if len(errs) > 0 {
		for _, e := range errs {
			if !p.add(e) {
				return
			}
		}
		return
	}

	for {
		rec, line, size, err := p.next(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			p.readError(err)
			return
		}
		if blank(rec) {
			continue
		}
		p.total++
		if p.total > p.lim.MaxRows {
			p.add(fileError(0, "too_many_rows", ""))
			return
		}
		if size > int64(p.lim.MaxRecordBytes) {
			if !p.add(fileError(line, "row_too_long", "")) {
				return
			}
			continue
		}
		if len(rec) != len(header) {
			if !p.add(fileError(line, "column_count", "")) {
				return
			}
			continue
		}
		p.parseRow(rec, line, cols)
		if p.res.Truncated {
			return
		}
	}
	if p.total == 0 {
		p.add(fileError(0, "no_data_rows", ""))
		return
	}
	if len(p.res.Errors) == 0 {
		assignKeys(p.res.Rows)
	}
}

// next reads one record and returns its first line and how many input bytes it spanned.
func (p *parser) next(r *csv.Reader) (rec []string, line int, size int64, err error) {
	before := r.InputOffset()
	rec, err = r.Read()
	if err != nil {
		return nil, 0, 0, err
	}
	line, _ = r.FieldPos(0)
	return rec, line, r.InputOffset() - before, nil
}

func (p *parser) readError(err error) {
	line := 0
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		line = pe.StartLine
	}
	p.add(fileError(line, "malformed_csv", ""))
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func (p *parser) parseRow(rec []string, line int, c columns) {
	row := Row{Line: line}
	ok := true
	reject := func(column, code, detail, value string) {
		ok = false
		p.add(RowError{Line: line, Column: column, Code: code, Detail: detail, Message: messages[code], Value: excerpt(value)})
	}

	date, code := parseDate(rec[c.date])
	switch {
	case code != "":
		reject("date", code, "", rec[c.date])
	case date.day.Year() < earliestYear || date.day.After(p.today.AddDate(0, 0, 1)):
		reject("date", "date_out_of_range", "", rec[c.date])
	default:
		row.PostedOn = date.day
		p.res.NumericDates = p.res.NumericDates || date.numeric
		p.res.DayFirstProven = p.res.DayFirstProven || date.dayFirstProof
	}

	row.Narration = cleanText(rec[c.narration])
	if utf8.RuneCountInString(row.Narration) > maxNarrationRunes {
		reject("narration", "narration_too_long", "", row.Narration)
	}
	if c.reference >= 0 {
		row.Reference = cleanText(rec[c.reference])
	}

	amount, column, code, detail := readAmount(rec, c)
	if code != "" {
		reject(column, code, detail, rec[valueIndex(c, column)])
	} else {
		row.Amount = amount
	}

	if ok {
		p.res.Rows = append(p.res.Rows, row)
	}
}

// readAmount returns the signed amount of a row, or the column, code and detail of the problem.
func readAmount(rec []string, c columns) (money.Kobo, string, string, string) {
	if c.amount >= 0 {
		k, err := money.ParseNGN(rec[c.amount])
		if err != nil {
			return 0, "amount", "invalid_amount", detailOf(err)
		}
		if k == 0 {
			return 0, "amount", "zero_amount", ""
		}
		return k, "", "", ""
	}
	debit, err := optionalAmount(rec[c.debit])
	if err != nil {
		return 0, "debit", "invalid_amount", detailOf(err)
	}
	credit, err := optionalAmount(rec[c.credit])
	if err != nil {
		return 0, "credit", "invalid_amount", detailOf(err)
	}
	switch {
	case debit < 0:
		return 0, "debit", "negative_in_split_column", ""
	case credit < 0:
		return 0, "credit", "negative_in_split_column", ""
	case debit != 0 && credit != 0:
		return 0, "debit", "both_debit_and_credit", ""
	case debit == 0 && credit == 0:
		return 0, "debit", "zero_amount", ""
	}
	return credit - debit, "", "", ""
}

// optionalAmount treats an empty cell or a lone dash as zero, which is how banks mark the unused
// side of a debit/credit pair. Everything else must be a valid amount.
func optionalAmount(s string) (money.Kobo, error) {
	if t := strings.TrimSpace(s); t == "" || t == "-" {
		return 0, nil
	}
	return money.ParseNGN(s)
}

func detailOf(err error) string {
	var pe *money.ParseError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func valueIndex(c columns, column string) int {
	switch column {
	case "debit":
		return c.debit
	case "credit":
		return c.credit
	}
	return c.amount
}

func excerpt(s string) string {
	s = cleanText(s)
	runes := []rune(s)
	if len(runes) > maxValueRunes {
		runes = runes[:maxValueRunes]
	}
	return string(runes)
}
```

- [ ] **Step 7: Run to verify pass**

Run: `gofmt -l internal/ingest && go vet ./internal/ingest/... && go test ./internal/ingest/csv/ -v`
Expected: all PASS. Likely adjustments if something fails: `csv.Reader` reports `column_count`-free records because `FieldsPerRecord = -1` (intended); if `TestHostile.../utf16` fails because the BOM check order differs, keep the BOM checks before the NUL check (UTF-16 text contains NULs).

- [ ] **Step 8: Commit**

```bash
git add internal/ingest
git commit -m "feat(ingest): parse nigerian bank csv with row errors"
```

---

### Task 6: Rule-based categorizer

**Files:**
- Create: `internal/ledger/categorize.go`
- Test: `internal/ledger/categorize_test.go`

**Interfaces:**
- Consumes: `money.Kobo`.
- Produces: `const ledger.CategorizerVersion = 1`; `type ledger.Category string` with `CategoryPOSSettlement`, `CategoryPayroll`, `CategoryRent`, `CategoryElectricity`, `CategoryAirtimeData`, `CategorySupplier`, `CategoryTransferIn`, `CategoryTransferOut`, `CategoryUncategorized`; `func ledger.Categorize(narration string, amount money.Kobo) (Category, string)` returning the category and the id of the rule that matched (`"none"` when uncategorized).

- [ ] **Step 1: Write the failing tests**

```go
// internal/ledger/categorize_test.go
package ledger

import (
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

func TestCategorize(t *testing.T) {
	in, out := money.Kobo(100000), money.Kobo(-100000)
	cases := []struct {
		narration string
		amount    money.Kobo
		want      Category
	}{
		{"POS SETTLEMENT 0501 TERMINAL 2044", in, CategoryPOSSettlement},
		{"pos settlement", in, CategoryPOSSettlement},
		{"NIP TRANSFER TO ADE STAFF SALARY JAN", out, CategoryPayroll},
		{"PAYROLL JAN 2026", out, CategoryPayroll},
		{"NIP TRANSFER TO LANDLORD RENT MARCH", out, CategoryRent},
		{"NEPA PREPAID TOKEN 4521-8890", out, CategoryElectricity},
		{"IKEJA ELECTRIC PAYMENT", out, CategoryElectricity},
		{"MTN AIRTIME 08031234567", out, CategoryAirtimeData},
		{"AIRTEL DATA BUNDLE", out, CategoryAirtimeData},
		{"PAYMENT TO SUPPLIER BOLA VENTURES", out, CategorySupplier},
		{"NIP TRANSFER FROM CHIDI OKAFOR", in, CategoryTransferIn},
		{"TRF TO EMEKA", out, CategoryTransferOut},
		{"", in, CategoryUncategorized},
		{"UNKNOWN THING", out, CategoryUncategorized},
	}
	for _, tc := range cases {
		got, rule := Categorize(tc.narration, tc.amount)
		if got != tc.want {
			t.Errorf("Categorize(%q, %d) = %s (%s), want %s", tc.narration, tc.amount, got, rule, tc.want)
		}
		if rule == "" {
			t.Errorf("rule id must never be empty for %q", tc.narration)
		}
	}
}

func TestCategorizeMatchesWholeWordsOnly(t *testing.T) {
	for _, narration := range []string{"CURRENT ACCOUNT MAINTENANCE", "RENTAL INCOME", "DATABASE HOSTING", "TRANSFERRED BALANCE", "POSITIVE ADJUSTMENT", "GLOBAL VENTURES"} {
		for _, amount := range []money.Kobo{-5000, 5000} {
			if got, rule := Categorize(narration, amount); got != CategoryUncategorized {
				t.Errorf("Categorize(%q, %d) = %s via %s; substrings must not match", narration, amount, got, rule)
			}
		}
	}
}

func TestCategorizeRespectsDirection(t *testing.T) {
	if got, _ := Categorize("POS SETTLEMENT", -5000); got == CategoryPOSSettlement {
		t.Error("a POS settlement is money in; an outflow with that text is not a settlement")
	}
	if got, _ := Categorize("SALARY", 5000); got == CategoryPayroll {
		t.Error("payroll is money out")
	}
}

func TestCategorizeIsDeterministicAndVersioned(t *testing.T) {
	a, ra := Categorize("NIP TRANSFER TO LANDLORD RENT", -100)
	b, rb := Categorize("NIP TRANSFER TO LANDLORD RENT", -100)
	if a != b || ra != rb {
		t.Fatal("categorization must be deterministic")
	}
	if CategorizerVersion != 1 {
		t.Fatalf("version is %d; bump it (and add a test for the new rules) whenever a rule changes", CategorizerVersion)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/ledger/ -run Categorize -v`
Expected: FAIL (`undefined: Categorize`).

- [ ] **Step 3: Write the categorizer**

```go
// internal/ledger/categorize.go
package ledger

import (
	"strings"
	"unicode"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// CategorizerVersion must be bumped whenever any rule changes. It is stored on every transaction.
const CategorizerVersion = 1

type Category string

const (
	CategoryPOSSettlement Category = "pos_settlement"
	CategoryPayroll       Category = "payroll"
	CategoryRent          Category = "rent"
	CategoryElectricity   Category = "electricity"
	CategoryAirtimeData   Category = "airtime_data"
	CategorySupplier      Category = "supplier"
	CategoryTransferIn    Category = "transfer_in"
	CategoryTransferOut   Category = "transfer_out"
	CategoryUncategorized Category = "uncategorized"
)

const ruleNone = "none"

type direction int

const (
	anyDirection direction = iota
	inflow
	outflow
)

type rule struct {
	id       string
	category Category
	dir      direction
	phrases  [][]string // each phrase is a sequence of whole words
}

// Rules run in order and the first match wins, so specific purposes (rent, payroll) are listed
// before the generic transfer rules. Keywords are guesses at Nigerian narrations (Owner Decision 6).
var rules = []rule{
	{"electricity-1", CategoryElectricity, outflow, words("NEPA", "PHCN", "ELECTRICITY", "IKEDC", "EKEDC", "EEDC", "AEDC", "KEDCO", "BEDC", "IKEJA ELECTRIC", "EKO ELECTRIC")},
	{"airtime-1", CategoryAirtimeData, outflow, words("AIRTIME", "VTU", "DATA", "MTN", "GLO", "AIRTEL", "9MOBILE")},
	{"payroll-1", CategoryPayroll, outflow, words("SALARY", "SALARIES", "PAYROLL", "WAGES")},
	{"rent-1", CategoryRent, outflow, words("RENT", "LANDLORD")},
	{"pos-1", CategoryPOSSettlement, inflow, words("POS SETTLEMENT", "POS SETT", "POS CREDIT", "NIBSS POS", "PAYSTACK", "FLUTTERWAVE", "MONNIFY")},
	{"supplier-1", CategorySupplier, outflow, words("SUPPLIER", "SUPPLIERS", "SUPPLIES", "PURCHASE", "PROCUREMENT")},
	{"transfer-in-1", CategoryTransferIn, inflow, words("TRANSFER", "TRF", "NIP", "NEFT", "USSD")},
	{"transfer-out-1", CategoryTransferOut, outflow, words("TRANSFER", "TRF", "NIP", "NEFT", "USSD")},
}

func words(phrases ...string) [][]string {
	out := make([][]string, len(phrases))
	for i, p := range phrases {
		out[i] = strings.Fields(p)
	}
	return out
}

// Categorize returns the category and the id of the rule that matched. Matching is on whole words
// (so RENT does not match CURRENT or RENTAL) and respects the sign of the amount.
func Categorize(narration string, amount money.Kobo) (Category, string) {
	tokens := tokenize(narration)
	for _, r := range rules {
		if r.dir == inflow && amount <= 0 || r.dir == outflow && amount >= 0 {
			continue
		}
		for _, phrase := range r.phrases {
			if hasPhrase(tokens, phrase) {
				return r.category, r.id
			}
		}
	}
	return CategoryUncategorized, ruleNone
}

func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func hasPhrase(tokens, phrase []string) bool {
	if len(phrase) == 0 || len(tokens) < len(phrase) {
		return false
	}
	for i := 0; i+len(phrase) <= len(tokens); i++ {
		match := true
		for j, w := range phrase {
			if tokens[i+j] != w {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Run to verify pass**

Run: `gofmt -l internal/ledger && go test ./internal/ledger/ -run Categorize -v`
Expected: all PASS. (The package only has this file so far, so it compiles on its own.)

- [ ] **Step 5: Commit**

```bash
git add internal/ledger
git commit -m "feat(ledger): add versioned rule-based categorizer"
```

---

### Task 7: Ledger service, accounts and transaction reads

**Files:**
- Create: `internal/ledger/model.go`, `internal/ledger/service.go`, `internal/ledger/accounts.go`, `internal/ledger/transactions.go`, `internal/ledger/cursor.go`
- Test: `internal/ledger/testenv_test.go`, `internal/ledger/accounts_test.go`, `internal/ledger/transactions_test.go`, `internal/ledger/cursor_test.go`

**Interfaces:**
- Consumes: `db.WithTx`, `audit.Write`, `authz.Can`, `authz.ParseRole`, `authz.ErrNoMembership`, `authz.CreateFinancialAccount`, `authz.ViewTransactions`, `money.Kobo`, `money.Money`, migrations from Task 3.
- Produces (package `ledger`):
  - Types: `Caller{UserID uuid.UUID; RequestID string}`; `Account{ID uuid.UUID; Name, Kind string; Opening, Balance money.Money; CreatedAt time.Time}` (JSON `id,name,kind,opening_balance,balance,created_at`); `Transaction{ID, AccountID uuid.UUID; PostedOn string; Amount money.Money; Narration, Category string; CreatedAt time.Time}` (JSON `id,account_id,posted_on,amount,narration,category,created_at`); `TransactionPage{Items []Transaction; NextCursor *string}` (JSON `items,next_cursor`)
  - Errors: `ErrNotFound`, `ErrForbidden`, `ErrInvalidAccount`, `ErrAccountExists`, `ErrAccountLimit`, `ErrInvalidCursor`, `ErrInvalidLimit`, `ErrBusy`, `ErrInternal`; `type RejectedError` is added in Task 8
  - `func NewService(pool *pgxpool.Pool) *Service` (`NewService(nil)` must not panic)
  - `(*Service).CreateAccount(ctx, c Caller, businessID uuid.UUID, name, kind string, opening money.Kobo) (Account, error)`
  - `(*Service).ListAccounts(ctx, businessID uuid.UUID) ([]Account, error)`
  - `(*Service).ListTransactions(ctx, businessID uuid.UUID, accountID *uuid.UUID, limit int, cursor string) (TransactionPage, error)`
  - `(*Service).GetTransaction(ctx, businessID, id uuid.UUID) (Transaction, error)`
  - Unexported helpers reused by Task 8: `requireRole(ctx, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) error`, `accountBalance(ctx, q rowQuerier, businessID, accountID uuid.UUID) (money.Kobo, error)`, `notFoundOr(err) error`, `expose(err) error`, `auditAllowed(ctx, tx pgx.Tx, c Caller, businessID uuid.UUID, entityType, entityID, action string, before, after any) error`
- Reads are authorized by the route middleware (`authz.Require(ViewTransactions)`), exactly as M1's `Get` and `ListMembers`; the service does not re-check them. Every read still filters by `business_id`, so a wrong id cannot cross tenants even if middleware were misconfigured.

- [ ] **Step 1: Write the shared test environment**

```go
// internal/ledger/testenv_test.go
package ledger_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

type env struct {
	svc  *ledger.Service
	pool *pgxpool.Pool
	ctx  context.Context
}

func newEnv(t *testing.T) *env {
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
	return &env{svc: ledger.NewService(pool), pool: pool, ctx: ctx}
}

func caller(user uuid.UUID) ledger.Caller { return ledger.Caller{UserID: user, RequestID: "req-test"} }

// business inserts a live business with owner as its owner and returns its id.
func (e *env) business(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.member(t, id, owner, "owner")
	return id
}

func (e *env) member(t *testing.T, businessID, user uuid.UUID, role string) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, $3)`, user, businessID, role); err != nil {
		t.Fatal(err)
	}
}

// account inserts an account directly (no audit row) and returns its id.
func (e *env) account(t *testing.T, businessID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, $2, 'bank', gen_random_uuid()) RETURNING id`,
		businessID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// txn inserts a transaction directly and returns its id.
func (e *env) txn(t *testing.T, businessID, accountID uuid.UUID, day string, kobo int64, external string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', $3, $4::date, $5, 'seed', 'uncategorized', 'none', 1) RETURNING id`,
		businessID, accountID, external, day, kobo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
```

- [ ] **Step 2: Write the failing cursor, account and transaction tests**

```go
// internal/ledger/cursor_test.go
package ledger

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorRoundTrip(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	id := uuid.New()
	gotDay, gotID, err := decodeCursor(encodeCursor(day, id))
	if err != nil || !gotDay.Equal(day) || gotID != id {
		t.Fatalf("round trip = %v %v %v", gotDay, gotID, err)
	}
}

func TestCursorRejectsTampering(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	id := uuid.NewString()
	bad := []string{
		"", "!!!", "not base64 at all", enc("not json"), enc(`{}`),
		enc(`{"d":"2026-01-05"}`), enc(`{"i":"` + id + `"}`),
		enc(`{"d":"2026-13-05","i":"` + id + `"}`), enc(`{"d":"2026-01-05","i":"nope"}`),
		enc(`{"d":"2026-01-05","i":"` + id + `","x":1}`), enc(`{"d":"2026-01-05","i":"` + id + `"}{}`),
		enc(`{"d":"2026-01-05","i":"00000000-0000-0000-0000-000000000000"}`),
		string(make([]byte, 300)),
	}
	for _, c := range bad {
		if _, _, err := decodeCursor(c); err == nil {
			t.Errorf("decodeCursor(%q) should fail", c)
		}
	}
}
```

```go
// internal/ledger/accounts_test.go
package ledger_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

func TestCreateAccountWritesAuditInTheSameTransaction(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, "  GTBank Main ", "bank", 250000)
	if err != nil {
		t.Fatal(err)
	}
	if acct.Name != "GTBank Main" || acct.Opening.Amount != 250000 || acct.Balance.Amount != 250000 || acct.Balance.Currency != "NGN" {
		t.Fatalf("unexpected account %+v", acct)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'create_financial_account' AND result = 'allowed' AND entity_id = $2`, biz, acct.ID.String()); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}

func TestCreateAccountValidation(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	cases := []struct {
		name, kind string
		opening    int64
	}{
		{"", "bank", 0}, {"   ", "bank", 0}, {string(make([]rune, 81)), "bank", 0},
		{"ok", "crypto", 0}, {"bad\x00name", "bank", 0}, {"line\nbreak", "bank", 0},
		{"too rich", "bank", 10_000_000_000_001}, {"too poor", "bank", -10_000_000_000_001},
	}
	for _, tc := range cases {
		if _, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, tc.name, tc.kind, ledgerKobo(tc.opening)); !errors.Is(err, ledger.ErrInvalidAccount) {
			t.Errorf("CreateAccount(%q, %q, %d) = %v, want ErrInvalidAccount", tc.name, tc.kind, tc.opening, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1`, biz); n != 0 {
		t.Errorf("rejected requests wrote %d audit rows", n)
	}
}

func TestCreateAccountDuplicateNameAndLimit(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	if _, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, "Main", "bank", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, "main", "cash", 0); !errors.Is(err, ledger.ErrAccountExists) {
		t.Fatalf("duplicate name: %v", err)
	}
	for i := 1; i < ledger.MaxAccountsPerBusiness; i++ {
		if _, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, "Account "+uuid.NewString()[:8], "bank", 0); err != nil {
			t.Fatalf("account %d: %v", i, err)
		}
	}
	if _, err := e.svc.CreateAccount(e.ctx, caller(owner), biz, "One too many", "bank", 0); !errors.Is(err, ledger.ErrAccountLimit) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestCreateAccountRoleRulesAreReCheckedInsideTheTransaction(t *testing.T) {
	e := newEnv(t)
	owner, accountant, viewer, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	biz := e.business(t, owner)
	e.member(t, biz, accountant, "accountant")
	e.member(t, biz, viewer, "viewer")
	if _, err := e.svc.CreateAccount(e.ctx, caller(accountant), biz, "Acc", "bank", 0); err != nil {
		t.Fatalf("an accountant may create accounts: %v", err)
	}
	if _, err := e.svc.CreateAccount(e.ctx, caller(viewer), biz, "View", "bank", 0); !errors.Is(err, ledger.ErrForbidden) {
		t.Fatalf("viewer: %v", err)
	}
	if _, err := e.svc.CreateAccount(e.ctx, caller(stranger), biz, "Nope", "bank", 0); err == nil || errors.Is(err, ledger.ErrForbidden) {
		t.Fatalf("a stranger has no membership at all: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM financial_accounts WHERE business_id = $1`, biz); n != 1 {
		t.Fatalf("accounts = %d, want only the accountant's", n)
	}
}

func TestListAccountsComputesBalanceFromOpeningPlusTransactions(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct, _ := e.svc.CreateAccount(e.ctx, caller(owner), biz, "Main", "bank", 100000)
	e.txn(t, biz, acct.ID, "2026-01-05", 125000050, "k1")
	e.txn(t, biz, acct.ID, "2026-01-06", -45000000, "k2")
	list, err := e.svc.ListAccounts(e.ctx, biz)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	if want := int64(100000 + 125000050 - 45000000); list[0].Balance.Amount != want || list[0].Opening.Amount != 100000 {
		t.Fatalf("balance = %d, want %d", list[0].Balance.Amount, want)
	}
}

func TestListAccountsOnlyReturnsThisBusinessAndNeverNull(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	e.account(t, bizA, "A only")
	list, err := e.svc.ListAccounts(e.ctx, bizB)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("business B must see none of A's accounts, got %v %v", list, err)
	}
}
```

`ledgerKobo` is a one-line helper in the test file: add to `accounts_test.go`:

```go
func ledgerKobo(v int64) money.Kobo { return money.Kobo(v) }
```

with the import `"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"`.

```go
// internal/ledger/transactions_test.go
package ledger_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

func seedMany(t *testing.T, e *env, biz, acct uuid.UUID, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		// Several rows share a day on purpose, so paging must break ties on id.
		e.txn(t, biz, acct, fmt.Sprintf("2026-01-%02d", 1+i%10), int64(100+i), fmt.Sprintf("seed-%d", i))
	}
}

func TestPaginationVisitsEveryRowExactlyOnceInOrder(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, "Main")
	seedMany(t, e, biz, acct, 60)

	seen := map[uuid.UUID]bool{}
	cursor, pages, lastDay := "", 0, "9999-99-99"
	for {
		page, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, tx := range page.Items {
			if seen[tx.ID] {
				t.Fatalf("row %s appeared twice", tx.ID)
			}
			seen[tx.ID] = true
			if tx.PostedOn > lastDay {
				t.Fatalf("order broke: %s after %s", tx.PostedOn, lastDay)
			}
			lastDay = tx.PostedOn
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if len(seen) != 60 || pages != 3 {
		t.Fatalf("saw %d rows in %d pages, want 60 in 3", len(seen), pages)
	}
}

func TestPaginationEdgesAndValidation(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, "Main")
	empty, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, "")
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("an empty ledger returns [] and no cursor: %+v %v", empty, err)
	}
	seedMany(t, e, biz, acct, 25)
	exact, _ := e.svc.ListTransactions(e.ctx, biz, nil, 25, "")
	if len(exact.Items) != 25 || exact.NextCursor != nil {
		t.Fatalf("exactly one full page has no next cursor: %d %v", len(exact.Items), exact.NextCursor)
	}
	for _, limit := range []int{0, -1, 101} {
		if _, err := e.svc.ListTransactions(e.ctx, biz, nil, limit, ""); !errors.Is(err, ledger.ErrInvalidLimit) {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
	if _, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, "garbage"); !errors.Is(err, ledger.ErrInvalidCursor) {
		t.Errorf("garbage cursor: %v", err)
	}
}

func TestListNeverCrossesBusinesses(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA, acctB := e.account(t, bizA, "A"), e.account(t, bizB, "B")
	seedMany(t, e, bizA, acctA, 30)
	idB := e.txn(t, bizB, acctB, "2026-01-01", 500, "b-1")

	pageA, _ := e.svc.ListTransactions(e.ctx, bizA, nil, 10, "")
	if pageA.NextCursor == nil {
		t.Fatal("expected a cursor")
	}
	// Business A's cursor and A's account id replayed against business B's ledger leak nothing.
	got, err := e.svc.ListTransactions(e.ctx, bizB, nil, 100, *pageA.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range got.Items {
		if tx.AccountID == acctA {
			t.Fatalf("business B saw business A's row %s", tx.ID)
		}
	}
	filtered, _ := e.svc.ListTransactions(e.ctx, bizB, &acctA, 100, "")
	if len(filtered.Items) != 0 {
		t.Fatalf("filtering B's ledger by A's account returned %d rows", len(filtered.Items))
	}
	mine, _ := e.svc.ListTransactions(e.ctx, bizB, nil, 100, "")
	if len(mine.Items) != 1 || mine.Items[0].ID != idB {
		t.Fatalf("business B should see exactly its own row: %+v", mine.Items)
	}
}

func TestGetTransactionIsScopedToTheBusiness(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA := e.account(t, bizA, "A")
	id := e.txn(t, bizA, acctA, "2026-01-05", -1575, "x")
	tx, err := e.svc.GetTransaction(e.ctx, bizA, id)
	if err != nil || tx.Amount.Amount != -1575 || tx.Amount.Currency != "NGN" || tx.PostedOn != "2026-01-05" {
		t.Fatalf("%+v %v", tx, err)
	}
	if _, err := e.svc.GetTransaction(e.ctx, bizB, id); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("another business's transaction id must look like it does not exist: %v", err)
	}
	if _, err := e.svc.GetTransaction(e.ctx, bizA, uuid.New()); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/ledger/ -v`
Expected: FAIL (`undefined: ledger.NewService`, `ledger.Caller`, and so on).

- [ ] **Step 4: Write model, service helpers and cursor**

```go
// internal/ledger/model.go
package ledger

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	MaxAccountsPerBusiness = 20
	DefaultPageSize        = 25
	MaxPageSize            = 100
)

// Caller identifies who is acting. It deliberately has no role: every write re-reads the real role
// under a lock inside its own transaction.
type Caller struct {
	UserID    uuid.UUID
	RequestID string
}

type Account struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Opening   money.Money `json:"opening_balance"`
	Balance   money.Money `json:"balance"`
	CreatedAt time.Time   `json:"created_at"`
}

type Transaction struct {
	ID        uuid.UUID   `json:"id"`
	AccountID uuid.UUID   `json:"account_id"`
	PostedOn  string      `json:"posted_on"`
	Amount    money.Money `json:"amount"`
	Narration string      `json:"narration"`
	Category  string      `json:"category"`
	CreatedAt time.Time   `json:"created_at"`
}

type TransactionPage struct {
	Items      []Transaction `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

var (
	ErrNotFound       = errors.New("not found")
	ErrForbidden      = errors.New("not allowed")
	ErrInvalidAccount = errors.New("invalid account")
	ErrAccountExists  = errors.New("account name already used")
	ErrAccountLimit   = errors.New("account limit reached")
	ErrInvalidCursor  = errors.New("invalid cursor")
	ErrInvalidLimit   = errors.New("invalid limit")
	ErrBusy           = errors.New("too many imports in progress")
	// ErrInternal wraps any unexpected failure; its message is fixed and the cause is reachable
	// with errors.Unwrap for server-side logging only.
	ErrInternal = errors.New("internal error")
)

type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }
```

```go
// internal/ledger/service.go
package ledger

import (
	"context"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const maxConcurrentImports = 4

type Service struct {
	pool  *pgxpool.Pool
	slots chan struct{} // bounds concurrent imports (memory and database load)
	now   func() time.Time
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, slots: make(chan struct{}, maxConcurrentImports), now: time.Now}
}

// expose passes typed sentinels through and hides everything else (driver and SQL text) behind ErrInternal.
func expose(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{
		ErrNotFound, ErrForbidden, ErrInvalidAccount, ErrAccountExists, ErrAccountLimit,
		ErrInvalidCursor, ErrInvalidLimit, ErrBusy, authz.ErrNoMembership,
	} {
		if errors.Is(err, known) {
			return known
		}
	}
	var rejected *RejectedError
	if errors.As(err, &rejected) {
		return rejected
	}
	return &internalError{cause: err}
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// requireRole locks the live business row (a concurrent soft delete waits), re-reads the caller's
// membership under a share lock, and enforces action against the role actually stored.
func requireRole(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) error {
	var live int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, businessID).Scan(&live); err != nil {
		return notFoundOr(err)
	}
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id = $1 AND user_id = $2 FOR SHARE`, businessID, c.UserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNoMembership
	}
	if err != nil {
		return err
	}
	real, ok := authz.ParseRole(role)
	if !ok || !authz.Can(real, action) {
		return ErrForbidden
	}
	return nil
}

func auditAllowed(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, entityType, entityID, action string, before, after any) error {
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, UserID: &c.UserID, EntityType: entityType, EntityID: entityID,
		Action: action, Result: audit.ResultAllowed, RequestID: c.RequestID, Before: before, After: after,
	})
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// accountBalance is opening balance plus the sum of the account's transactions. The sum is taken
// as numeric and range-checked here, so an out-of-range total is an error, never a wrapped number.
func accountBalance(ctx context.Context, q rowQuerier, businessID, accountID uuid.UUID) (money.Kobo, error) {
	var text string
	err := q.QueryRow(ctx, `
		SELECT (a.opening_balance_kobo + COALESCE(SUM(t.amount_kobo), 0))::text
		FROM financial_accounts a LEFT JOIN transactions t ON t.account_id = a.id
		WHERE a.id = $1 AND a.business_id = $2
		GROUP BY a.id`, accountID, businessID).Scan(&text)
	if err != nil {
		return 0, notFoundOr(err)
	}
	return parseBalance(text)
}

var errBalanceRange = errors.New("balance is outside the int64 range")

func parseBalance(text string) (money.Kobo, error) {
	n, ok := new(big.Int).SetString(text, 10)
	if !ok || !n.IsInt64() {
		return 0, errBalanceRange
	}
	return money.Kobo(n.Int64()), nil
}
```

```go
// internal/ledger/cursor.go
package ledger

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
)

const maxCursorLen = 200

type cursor struct {
	Day string    `json:"d"`
	ID  uuid.UUID `json:"i"`
}

func encodeCursor(day time.Time, id uuid.UUID) string {
	raw, _ := json.Marshal(cursor{Day: day.Format("2006-01-02"), ID: id}) // two plain fields cannot fail to marshal
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeCursor is strict: any malformed, padded, extended or zero-id cursor is ErrInvalidCursor.
func decodeCursor(s string) (time.Time, uuid.UUID, error) {
	if s == "" || len(s) > maxCursorLen {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c cursor
	if err := dec.Decode(&c); err != nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	day, err := time.Parse("2006-01-02", c.Day)
	if err != nil || c.ID == uuid.Nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	return day, c.ID, nil
}
```

- [ ] **Step 5: Write accounts and transaction reads**

```go
// internal/ledger/accounts.go
package ledger

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	uniqueViolation = "23505"
	maxAccountName  = 80
)

type accountState struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Opening int64     `json:"opening_balance_kobo"`
}

func cleanAccountName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxAccountName {
		return "", ErrInvalidAccount
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return "", ErrInvalidAccount
		}
	}
	return name, nil
}

func validKind(kind string) bool { return kind == "bank" || kind == "cash" || kind == "wallet" }

// CreateAccount adds a financial account. The business row is locked FOR UPDATE so two concurrent
// creations cannot both pass the per-business cap, and the role is re-read under lock.
func (s *Service) CreateAccount(ctx context.Context, c Caller, businessID uuid.UUID, name, kind string, opening money.Kobo) (Account, error) {
	clean, err := cleanAccountName(name)
	if err != nil {
		return Account{}, err
	}
	if !validKind(kind) || opening > money.MaxKobo || opening < -money.MaxKobo {
		return Account{}, ErrInvalidAccount
	}
	var acct Account
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var live int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, businessID).Scan(&live); err != nil {
			return notFoundOr(err)
		}
		if err := requireRole(ctx, tx, c, businessID, authz.CreateFinancialAccount); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM financial_accounts WHERE business_id = $1 AND deleted_at IS NULL`, businessID).Scan(&count); err != nil {
			return err
		}
		if count >= MaxAccountsPerBusiness {
			return ErrAccountLimit
		}
		var openingKobo int64
		err := tx.QueryRow(ctx, `
			INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, name, kind, opening_balance_kobo, created_at`,
			businessID, clean, kind, int64(opening), c.UserID).
			Scan(&acct.ID, &acct.Name, &acct.Kind, &openingKobo, &acct.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return ErrAccountExists
			}
			return err
		}
		acct.Opening, acct.Balance = money.NGN(money.Kobo(openingKobo)), money.NGN(money.Kobo(openingKobo))
		return auditAllowed(ctx, tx, c, businessID, "financial_account", acct.ID.String(), string(authz.CreateFinancialAccount),
			nil, accountState{ID: acct.ID, Name: acct.Name, Kind: acct.Kind, Opening: openingKobo})
	})
	if err != nil {
		return Account{}, expose(err)
	}
	return acct, nil
}

// ListAccounts returns the business's live accounts with balances. Authorization is the route's job.
func (s *Service) ListAccounts(ctx context.Context, businessID uuid.UUID) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, a.kind, a.opening_balance_kobo, a.created_at,
		       (a.opening_balance_kobo + COALESCE(SUM(t.amount_kobo), 0))::text
		FROM financial_accounts a LEFT JOIN transactions t ON t.account_id = a.id
		WHERE a.business_id = $1 AND a.deleted_at IS NULL
		GROUP BY a.id
		ORDER BY a.created_at, a.id
		LIMIT $2`, businessID, MaxAccountsPerBusiness)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		var opening int64
		var balanceText string
		if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &opening, &a.CreatedAt, &balanceText); err != nil {
			return nil, expose(err)
		}
		balance, err := parseBalance(balanceText)
		if err != nil {
			return nil, expose(err)
		}
		a.Opening, a.Balance = money.NGN(money.Kobo(opening)), money.NGN(balance)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, expose(err)
	}
	return out, nil
}
```

```go
// internal/ledger/transactions.go
package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const transactionColumns = `id, account_id, posted_on, amount_kobo, narration, category, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanTransaction(row scanner) (Transaction, error) {
	var tx Transaction
	var day time.Time
	var kobo int64
	if err := row.Scan(&tx.ID, &tx.AccountID, &day, &kobo, &tx.Narration, &tx.Category, &tx.CreatedAt); err != nil {
		return Transaction{}, err
	}
	tx.PostedOn = day.Format("2006-01-02")
	tx.Amount = money.NGN(money.Kobo(kobo))
	return tx, nil
}

// ListTransactions pages through the business's transactions newest first by (posted_on, id).
// cursor is empty for the first page. Authorization is the route's job; business_id scoping here is
// defence in depth, so a foreign cursor or account id can only ever return this business's rows.
func (s *Service) ListTransactions(ctx context.Context, businessID uuid.UUID, accountID *uuid.UUID, limit int, cursorText string) (TransactionPage, error) {
	if limit < 1 || limit > MaxPageSize {
		return TransactionPage{}, ErrInvalidLimit
	}
	var afterDay *time.Time
	var afterID *uuid.UUID
	if cursorText != "" {
		day, id, err := decodeCursor(cursorText)
		if err != nil {
			return TransactionPage{}, err
		}
		afterDay, afterID = &day, &id
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+transactionColumns+`
		FROM transactions
		WHERE business_id = $1
		  AND ($2::uuid IS NULL OR account_id = $2::uuid)
		  AND ($3::date IS NULL OR (posted_on, id) < ($3::date, $4::uuid))
		ORDER BY posted_on DESC, id DESC
		LIMIT $5`, businessID, accountID, afterDay, afterID, limit+1)
	if err != nil {
		return TransactionPage{}, expose(err)
	}
	defer rows.Close()
	page := TransactionPage{Items: []Transaction{}}
	for rows.Next() {
		tx, err := scanTransaction(rows)
		if err != nil {
			return TransactionPage{}, expose(err)
		}
		page.Items = append(page.Items, tx)
	}
	if err := rows.Err(); err != nil {
		return TransactionPage{}, expose(err)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		day, _ := time.Parse("2006-01-02", last.PostedOn) // formatted by scanTransaction
		next := encodeCursor(day, last.ID)
		page.NextCursor = &next
	}
	return page, nil
}

// GetTransaction returns one transaction of this business, or ErrNotFound for any other id.
func (s *Service) GetTransaction(ctx context.Context, businessID, id uuid.UUID) (Transaction, error) {
	tx, err := scanTransaction(s.pool.QueryRow(ctx,
		`SELECT `+transactionColumns+` FROM transactions WHERE id = $1 AND business_id = $2`, id, businessID))
	if err != nil {
		return Transaction{}, expose(notFoundOr(err))
	}
	return tx, nil
}
```

`RejectedError` is referenced by `expose` and is defined in Task 8; to keep this task compiling on its own, add this stub-free definition to `model.go` now (Task 8 does not redefine it):

```go
// RejectedError reports a CSV that failed validation. Nothing was saved.
type RejectedError struct {
	Errors    []csvingest.RowError
	Truncated bool
}

func (e *RejectedError) Error() string { return "csv import rejected" }
```

with the import `csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"` added to `model.go`.

- [ ] **Step 6: Run to verify pass**

Run: `gofmt -l internal/ledger && go vet ./internal/ledger/ && go test ./internal/ledger/ -v`
Expected: all PASS. Confirm the pgx array/pointer handling here: `go doc github.com/jackc/pgx/v5 Rows` and, if `*uuid.UUID` nil does not map to NULL, switch to `pgtype.UUID` (the test `TestListNeverCrossesBusinesses` exercises both nil and non-nil).

- [ ] **Step 7: Commit**

```bash
git add internal/ledger
git commit -m "feat(ledger): add accounts and cursor-paged transaction reads"
```

---

### Task 8: Idempotent CSV import service

**Files:**
- Create: `internal/ledger/import.go`
- Test: `internal/ledger/import_test.go`, `internal/ledger/import_internal_test.go`

**Interfaces:**
- Consumes: Task 5 `csvingest.Parse`, `csvingest.DefaultLimits`, `csvingest.Row`, `csvingest.Result`; Task 6 `Categorize`, `CategorizerVersion`; Task 7 `requireRole`, `accountBalance`, `auditAllowed`, `notFoundOr`, `expose`, `ErrBusy`, `RejectedError`; `db.WithTx`; `authz.ImportTransactions`.
- Produces:
  - `type ImportResult struct { ImportID uuid.UUID; RowsTotal, RowsInserted, RowsDuplicate int; Balance money.Money; Warnings []string }` (JSON `import_id,rows_total,rows_inserted,rows_duplicate,balance,warnings`; `warnings` is always an array)
  - `func (s *Service) ImportCSV(ctx context.Context, c Caller, businessID, accountID uuid.UUID, data []byte) (ImportResult, error)`; errors: `*RejectedError` (422), `ErrBusy` (429), `ErrNotFound`, `authz.ErrNoMembership`, `ErrForbidden`, `ErrInternal`
  - Warning code `"date_order_unconfirmed"`

Behaviour contract: acquire an import slot (non-blocking) → parse (CPU, outside any transaction) → one transaction: `SET LOCAL statement_timeout = '20s'`, `requireRole(ImportTransactions)`, lock the live account of this business `FOR SHARE`, insert the `imports` row, insert transactions sorted by `external_id` with `ON CONFLICT (account_id, source, external_id) DO NOTHING`, update the import counts, compute the balance, write the audit row. Any failure rolls back everything.

- [ ] **Step 1: Write the failing import tests**

```go
// internal/ledger/import_test.go
package ledger_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

const statement = "Trans Date,Narration,Debit,Credit,Balance\n" +
	"05/01/2026,POS SETTLEMENT 0501,0.00,\"1,250,000.50\",\"1,250,000.50\"\n" +
	"06/01/2026,NIP TRANSFER TO ADE STAFF SALARY JAN,\"450,000.00\",0.00,\"800,000.50\"\n" +
	"13/01/2026,MTN AIRTIME 08031234567,500.00,,\"799,500.50\"\n"

const statementTotal = 125000050 - 45000000 - 50000 // kobo

type importSetup struct {
	e     *env
	owner uuid.UUID
	biz   uuid.UUID
	acct  uuid.UUID
}

func setupImport(t *testing.T) importSetup {
	t.Helper()
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	return importSetup{e: e, owner: owner, biz: biz, acct: e.account(t, biz, "Main")}
}

func (s importSetup) run(t *testing.T, data string) (ledger.ImportResult, error) {
	t.Helper()
	return s.e.svc.ImportCSV(s.e.ctx, caller(s.owner), s.biz, s.acct, []byte(data))
}

func TestImportStoresCategorizesAndAuditsInOneTransaction(t *testing.T) {
	s := setupImport(t)
	res, err := s.run(t, statement)
	if err != nil {
		t.Fatal(err)
	}
	if res.RowsTotal != 3 || res.RowsInserted != 3 || res.RowsDuplicate != 0 || res.Balance.Amount != statementTotal || res.Balance.Currency != "NGN" {
		t.Fatalf("unexpected result %+v", res)
	}
	if res.Warnings == nil || len(res.Warnings) != 0 {
		t.Fatalf("13/01 proves day-first, so no warnings and a non-nil slice: %#v", res.Warnings)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1 AND import_id = $2`, s.biz, res.ImportID); n != 3 {
		t.Fatalf("stored %d rows", n)
	}
	var category string
	if err := s.e.pool.QueryRow(s.e.ctx, `SELECT category FROM transactions WHERE business_id = $1 AND narration LIKE 'POS SETTLEMENT%'`, s.biz).Scan(&category); err != nil || category != "pos_settlement" {
		t.Fatalf("category = %q, %v", category, err)
	}
	var after string
	if err := s.e.pool.QueryRow(s.e.ctx, `SELECT after_state::text FROM audit_events WHERE business_id = $1 AND action = 'import_transactions' AND result = 'allowed'`, s.biz).Scan(&after); err != nil {
		t.Fatalf("expected exactly one allowed audit row: %v", err)
	}
	for _, leaked := range []string{"POS SETTLEMENT", "SALARY", "08031234567"} {
		if strings.Contains(after, leaked) {
			t.Fatalf("audit state must hold counts and ids only, found %q in %s", leaked, after)
		}
	}
}

func TestReimportIsIdempotent(t *testing.T) {
	s := setupImport(t)
	first, err := s.run(t, statement)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.run(t, statement)
	if err != nil {
		t.Fatal(err)
	}
	if second.RowsInserted != 0 || second.RowsDuplicate != 3 || second.RowsTotal != 3 {
		t.Fatalf("re-import counts %+v", second)
	}
	if second.Balance != first.Balance {
		t.Fatalf("balance changed on re-import: %+v vs %+v", first.Balance, second.Balance)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 3 {
		t.Fatalf("rows = %d after re-import, want 3", n)
	}
	if n := s.e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'import_transactions'`, s.biz); n != 2 {
		t.Fatalf("each import attempt is audited: %d", n)
	}
}

func TestReformattedReexportDoesNotDuplicate(t *testing.T) {
	s := setupImport(t)
	if _, err := s.run(t, statement); err != nil {
		t.Fatal(err)
	}
	reformatted := "\xef\xbb\xbfValue Date,Transaction Date,Details,Debit (NGN),Credit (NGN),Running Balance\r\n" +
		"05/01/2026,05/01/2026,pos  settlement 0501,,\"₦1,250,000.50\",1\r\n" +
		"06/01/2026,06/01/2026,\"NIP TRANSFER TO ADE STAFF\nSALARY JAN\",\"450,000.00\",,2\r\n" +
		"13/01/2026,13/01/2026,MTN AIRTIME 08031234567,500,,3\r\n"
	res, err := s.run(t, reformatted)
	if err != nil {
		t.Fatal(err)
	}
	if res.RowsInserted != 0 || res.RowsDuplicate != 3 {
		t.Fatalf("a reformatted export of the same transactions must dedupe: %+v", res)
	}
}

func TestGenuineRepeatsSurviveAndStayStable(t *testing.T) {
	s := setupImport(t)
	twice := "Date,Narration,Amount\n05/01/2026,POS WITHDRAWAL,-500\n05/01/2026,POS WITHDRAWAL,-500\n13/01/2026,x,1\n"
	first, err := s.run(t, twice)
	if err != nil || first.RowsInserted != 3 {
		t.Fatalf("two identical rows on one day are two transactions: %+v %v", first, err)
	}
	second, _ := s.run(t, twice)
	if second.RowsInserted != 0 || second.RowsDuplicate != 3 {
		t.Fatalf("and re-import still adds nothing: %+v", second)
	}
}

func TestOverlappingStatementsUnion(t *testing.T) {
	s := setupImport(t)
	a := "Date,Narration,Amount\n01/01/2026,a,100\n02/01/2026,b,200\n13/01/2026,c,300\n"
	b := "Date,Narration,Amount\n13/01/2026,c,300\n14/01/2026,d,400\n15/01/2026,e,500\n"
	if _, err := s.run(t, a); err != nil {
		t.Fatal(err)
	}
	res, err := s.run(t, b)
	if err != nil || res.RowsInserted != 2 || res.RowsDuplicate != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if res.Balance.Amount != 100+200+300+400+500 {
		t.Fatalf("balance %d", res.Balance.Amount)
	}
}

func TestRejectedFileSavesNothing(t *testing.T) {
	s := setupImport(t)
	bad := "Date,Narration,Amount\n05/01/2026,good,100\n31/02/2026,bad date,5\n06/01/2026,bad amount,1e3\n"
	_, err := s.run(t, bad)
	var rejected *ledger.RejectedError
	if !errors.As(err, &rejected) || len(rejected.Errors) != 2 || rejected.Errors[0].Line != 3 || rejected.Errors[1].Line != 4 {
		t.Fatalf("want a RejectedError with two row errors, got %v", err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
		t.Fatalf("a rejected file saved %d rows", n)
	}
	if n := s.e.count(t, `SELECT count(*) FROM imports`); n != 0 {
		t.Fatalf("a rejected file left %d import rows", n)
	}
	if n := s.e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1`, s.biz); n != 0 {
		t.Fatalf("a rejected file wrote %d audit rows", n)
	}
}

func TestImportRollsBackWhenAuditFails(t *testing.T) {
	s := setupImport(t)
	if _, err := s.e.pool.Exec(s.e.ctx, `
		CREATE FUNCTION fail_import_audit() RETURNS trigger AS $$
		BEGIN
			IF NEW.action = 'import_transactions' THEN RAISE EXCEPTION 'audit down'; END IF;
			RETURN NEW;
		END; $$ LANGUAGE plpgsql`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `CREATE TRIGGER fail_import_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION fail_import_audit()`); err != nil {
		t.Fatal(err)
	}
	_, err := s.run(t, statement)
	if err == nil || !errors.Is(err, ledger.ErrInternal) {
		t.Fatalf("want ErrInternal, got %v", err)
	}
	if strings.Contains(err.Error(), "audit down") {
		t.Fatal("driver text must not escape the service")
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
		t.Fatalf("the data committed without its audit row: %d rows", n)
	}
	if n := s.e.count(t, `SELECT count(*) FROM imports`); n != 0 {
		t.Fatalf("import row survived the rollback: %d", n)
	}
}

func TestImportIntoForeignAccountIsNotFound(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA := e.account(t, bizA, "A account")
	// B is a legitimate owner of business B and names A's account id in B's own business.
	_, err := e.svc.ImportCSV(e.ctx, caller(b), bizB, acctA, []byte(statement))
	if !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	// B has no membership in A at all.
	_, err = e.svc.ImportCSV(e.ctx, caller(b), bizA, acctA, []byte(statement))
	if !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("want ErrNoMembership, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
		t.Fatalf("cross-tenant import stored %d rows", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE action = 'import_transactions'`); n != 0 {
		t.Fatalf("failed attempts must not write allowed rows: %d", n)
	}
}

func TestImportRoleAndAccountStateChecks(t *testing.T) {
	s := setupImport(t)
	viewer, accountant := uuid.New(), uuid.New()
	s.e.member(t, s.biz, viewer, "viewer")
	s.e.member(t, s.biz, accountant, "accountant")
	if _, err := s.e.svc.ImportCSV(s.e.ctx, caller(viewer), s.biz, s.acct, []byte(statement)); !errors.Is(err, ledger.ErrForbidden) {
		t.Fatalf("viewer: %v", err)
	}
	if _, err := s.e.svc.ImportCSV(s.e.ctx, caller(accountant), s.biz, s.acct, []byte(statement)); err != nil {
		t.Fatalf("accountant: %v", err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, s.acct); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, statement); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("soft-deleted account: %v", err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE businesses SET deleted_at = now() WHERE id = $1`, s.biz); err != nil {
		t.Fatal(err)
	}
	if _, err := s.e.svc.ImportCSV(s.e.ctx, caller(s.owner), s.biz, s.e.account(t, s.biz, "Other"), []byte(statement)); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("soft-deleted business: %v", err)
	}
}

func TestUnconfirmedDateOrderIsWarnedNotBlocked(t *testing.T) {
	s := setupImport(t)
	res, err := s.run(t, "Date,Narration,Amount\n05/01/2026,a,100\n06/01/2026,b,200\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != "date_order_unconfirmed" {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestConcurrentIdenticalImports(t *testing.T) {
	s := setupImport(t)
	var b strings.Builder
	b.WriteString("Date,Narration,Amount\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "%02d/01/2026,row %d,%d\n", 1+i%28, i, 100+i)
	}
	data := b.String()
	var wg sync.WaitGroup
	results := make([]ledger.ImportResult, 4)
	errs := make([]error, 4)
	start := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = s.run(t, data)
		}(i)
	}
	close(start)
	wg.Wait()
	inserted := 0
	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("import %d failed: %v", i, errs[i])
		}
		inserted += results[i].RowsInserted
	}
	if inserted != 200 {
		t.Fatalf("rows inserted across racing imports = %d, want exactly 200", inserted)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 200 {
		t.Fatalf("stored %d rows, want 200", n)
	}
}

func TestOppositeRowOrderDoesNotDeadlock(t *testing.T) {
	s := setupImport(t)
	var forward, backward []string
	for i := 0; i < 300; i++ {
		forward = append(forward, fmt.Sprintf("%02d/01/2026,row %d,%d", 1+i%28, i, 100+i))
	}
	for i := len(forward) - 1; i >= 0; i-- {
		backward = append(backward, forward[i])
	}
	header := "Date,Narration,Amount\n"
	var wg sync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	for i, rows := range [][]string{forward, backward} {
		wg.Add(1)
		go func(i int, rows []string) {
			defer wg.Done()
			<-start
			_, errs[i] = s.run(t, header+strings.Join(rows, "\n")+"\n")
		}(i, rows)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("import %d: %v (rows must be inserted in a fixed order to avoid deadlocks)", i, err)
		}
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 300 {
		t.Fatalf("stored %d rows, want 300", n)
	}
}
```

```go
// internal/ledger/import_internal_test.go
package ledger

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestImportSlotsAreBounded(t *testing.T) {
	svc := NewService(nil) // the slot check happens before any database access
	for i := 0; i < maxConcurrentImports; i++ {
		svc.slots <- struct{}{}
	}
	_, err := svc.ImportCSV(context.Background(), Caller{UserID: uuid.New()}, uuid.New(), uuid.New(), []byte("x"))
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy with every slot taken, got %v", err)
	}
	<-svc.slots
	if cap(svc.slots) != maxConcurrentImports {
		t.Fatalf("slot capacity %d", cap(svc.slots))
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/ledger/ -run 'Import|Reimport|Reformatted|Genuine|Overlapping|Rejected|Rolls|Foreign|Concurrent|Opposite|Unconfirmed' -v`
Expected: FAIL (`s.e.svc.ImportCSV undefined`).

- [ ] **Step 3: Write the import service**

```go
// internal/ledger/import.go
package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	importStatementTimeout = "20s"
	warnDateOrder          = "date_order_unconfirmed"
)

type ImportResult struct {
	ImportID      uuid.UUID   `json:"import_id"`
	RowsTotal     int         `json:"rows_total"`
	RowsInserted  int         `json:"rows_inserted"`
	RowsDuplicate int         `json:"rows_duplicate"`
	Balance       money.Money `json:"balance"`
	Warnings      []string    `json:"warnings"`
}

// importState is the audit snapshot: ids, hashes and counts only, never narrations or amounts.
type importState struct {
	ImportID      uuid.UUID `json:"import_id"`
	AccountID     uuid.UUID `json:"account_id"`
	FileSHA256    string    `json:"file_sha256"`
	Bytes         int       `json:"bytes"`
	RowsTotal     int       `json:"rows_total"`
	RowsInserted  int       `json:"rows_inserted"`
	RowsDuplicate int       `json:"rows_duplicate"`
}

const insertTransactionsSQL = `
	INSERT INTO transactions
		(business_id, account_id, source, external_id, posted_on, amount_kobo, narration,
		 category, category_rule, categorizer_version, import_id)
	SELECT $1::uuid, $2::uuid, 'csv', r.external_id, r.posted_on, r.amount_kobo, r.narration,
	       r.category, r.rule, $9::int, $10::uuid
	FROM unnest($3::text[], $4::date[], $5::bigint[], $6::text[], $7::text[], $8::text[])
	     AS r(external_id, posted_on, amount_kobo, narration, category, rule)
	ON CONFLICT (account_id, source, external_id) DO NOTHING`

// ImportCSV validates the whole file, then stores it in one transaction. Re-importing the same
// transactions inserts nothing and leaves the balance unchanged (the dedupe key and the unique
// constraint make the second run a no-op). Any invalid row rejects the file with *RejectedError.
func (s *Service) ImportCSV(ctx context.Context, c Caller, businessID, accountID uuid.UUID, data []byte) (ImportResult, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return ImportResult{}, ErrBusy
	}

	parsed := csvingest.Parse(data, s.now(), csvingest.DefaultLimits())
	if !parsed.OK() {
		return ImportResult{}, &RejectedError{Errors: parsed.Errors, Truncated: parsed.Truncated}
	}

	// A fixed insertion order stops two overlapping imports from locking the same keys in
	// opposite orders and deadlocking.
	rows := append([]csvingest.Row(nil), parsed.Rows...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ExternalID < rows[j].ExternalID })
	externalIDs := make([]string, len(rows))
	days := make([]time.Time, len(rows))
	amounts := make([]int64, len(rows))
	narrations := make([]string, len(rows))
	categories := make([]string, len(rows))
	ruleIDs := make([]string, len(rows))
	for i, row := range rows {
		category, ruleID := Categorize(row.Narration, row.Amount)
		externalIDs[i], days[i], amounts[i], narrations[i] = row.ExternalID, row.PostedOn, int64(row.Amount), row.Narration
		categories[i], ruleIDs[i] = string(category), ruleID
	}
	sum := sha256.Sum256(data)
	fileHash := hex.EncodeToString(sum[:])

	result := ImportResult{ImportID: uuid.New(), RowsTotal: len(rows), Warnings: []string{}}
	if parsed.NumericDates && !parsed.DayFirstProven {
		result.Warnings = append(result.Warnings, warnDateOrder)
	}

	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '`+importStatementTimeout+`'`); err != nil {
			return err
		}
		if err := requireRole(ctx, tx, c, businessID, authz.ImportTransactions); err != nil {
			return err
		}
		var one int
		if err := tx.QueryRow(ctx, `
			SELECT 1 FROM financial_accounts WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL FOR SHARE`,
			accountID, businessID).Scan(&one); err != nil {
			return notFoundOr(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO imports (id, business_id, account_id, uploaded_by, file_sha256, byte_size, rows_total)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			result.ImportID, businessID, accountID, c.UserID, fileHash, len(data), len(rows)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, insertTransactionsSQL,
			businessID, accountID, externalIDs, days, amounts, narrations, categories, ruleIDs,
			CategorizerVersion, result.ImportID)
		if err != nil {
			return err
		}
		result.RowsInserted = int(tag.RowsAffected())
		result.RowsDuplicate = len(rows) - result.RowsInserted
		if _, err := tx.Exec(ctx, `UPDATE imports SET rows_inserted = $2, rows_duplicate = $3 WHERE id = $1`,
			result.ImportID, result.RowsInserted, result.RowsDuplicate); err != nil {
			return err
		}
		balance, err := accountBalance(ctx, tx, businessID, accountID)
		if err != nil {
			return err
		}
		result.Balance = money.NGN(balance)
		return auditAllowed(ctx, tx, c, businessID, "import", result.ImportID.String(), string(authz.ImportTransactions), nil,
			importState{
				ImportID: result.ImportID, AccountID: accountID, FileSHA256: fileHash, Bytes: len(data),
				RowsTotal: result.RowsTotal, RowsInserted: result.RowsInserted, RowsDuplicate: result.RowsDuplicate,
			})
	})
	if err != nil {
		return ImportResult{}, expose(err)
	}
	return result, nil
}
```

- [ ] **Step 4: Run to verify pass**

Run: `gofmt -l internal/ledger && go vet ./internal/ledger/ && go test ./internal/ledger/ -v`
Expected: all PASS. Then run the race-sensitive tests repeatedly: `go test ./internal/ledger/ -run 'Concurrent|Opposite' -count=10 -v` (all PASS every time). If `unnest` rejects the Go slice types, confirm pgx's array encoding for `[]time.Time` to `date[]` with a one-off check (`go doc github.com/jackc/pgx/v5/pgtype`) and convert dates to `[]string` formatted `2006-01-02` with `$4::date[]` as a fallback; the test suite proves which works.

- [ ] **Step 5: Commit**

```bash
git add internal/ledger
git commit -m "feat(ledger): add idempotent all-or-nothing csv import"
```

---

### Task 9: HTTP handlers, route wiring, rate-limit coverage

**Files:**
- Create: `internal/ledger/handlers.go`
- Modify: `internal/httpx/response.go`, `internal/httpx/response_test.go`, `internal/business/handlers.go` (variadic mounts), `internal/server/server.go`, `internal/server/routes_test.go`, `internal/server/integration_test.go`, `internal/server/ratelimit_test.go`, `cmd/api/main.go`

**Interfaces:**
- Consumes: Task 7/8 service methods and errors; `authz.Require`, `authz.RoleLookup`, `authz.BusinessIDFrom`, `authn.UserIDFrom`, `audit.WriteDetached`, `httpx.DecodeJSON`, `httpx.WriteDecodeError`, `httpx.WriteJSON`, `httpx.WriteError`, `httpx.RequestIDFrom`.
- Produces:
  - `func httpx.WriteErrorDetails(w http.ResponseWriter, r *http.Request, status int, code, message string, details any)` (adds `error.details`; `WriteError` output is unchanged)
  - `func ledger.Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router)` mounting inside `/{business_id}`:
    - `POST /accounts` (`create_financial_account`) body `{"name":"GTBank Main","kind":"bank","opening_balance":{"amount":0,"currency":"NGN"}}` returns 201 `Account`
    - `GET /accounts` (`view_transactions`) returns 200 `[]Account`
    - `POST /accounts/{account_id}/imports` (`import_transactions`) raw CSV body, returns 201 `ImportResult`; 422 `unprocessable` with `error.details = {"rows": [...], "truncated": bool}`; 413 `payload_too_large`; 415 `unsupported_media_type`; 429 `rate_limited` when all import slots are busy
    - `GET /transactions?limit=&cursor=&account_id=` (`view_transactions`) returns 200 `TransactionPage`
    - `GET /transactions/{transaction_id}` (`view_transactions`) returns 200 `Transaction`
  - `func business.Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, mounts ...func(chi.Router)) func(chi.Router)` (existing callers compile unchanged; each mount runs inside the `/{business_id}` route)
  - `server.Deps` gains `Ledger *ledger.Service`
  - Route count: `{business_id}` routes grow from 7 to 12.

- [ ] **Step 1: Write the failing tests (details envelope, route count, rate-limit coverage)**

Append to `internal/httpx/response_test.go`:

```go
func TestWriteErrorDetailsAddsDetailsOnlyWhenGiven(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	WriteErrorDetails(rec, req, 422, "unprocessable", "The file could not be imported.", map[string]any{"rows": []string{"x"}})
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 422 || body.Error.Code != "unprocessable" || body.Error.Details["rows"] == nil {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), err)
	}
	plain := httptest.NewRecorder()
	WriteError(plain, req, 404, "not_found", "Not found.")
	if strings.Contains(plain.Body.String(), "details") {
		t.Fatalf("WriteError must not emit a details key: %s", plain.Body.String())
	}
}
```

(add imports `encoding/json`, `net/http/httptest`, `strings` if the file does not already have them).

In `internal/server/routes_test.go` change the expected count and the Deps:

```go
	if got := checkRouteGating(t, h, issuer); got != 12 {
		t.Fatalf("walked %d business_id routes, want 12", got)
	}
```

and in `buildAPI`, add `Ledger: ledger.NewService(pool),` to the `Deps` literal (import `ledger`). In `internal/server/integration_test.go` `setup`, add `Ledger: ledger.NewService(pool),` to the `server.Deps` literal. In `internal/server/ratelimit_test.go`, add `Ledger: ledger.NewService(nil),` to `limitedServer`'s `Deps` and this test:

```go
func TestLedgerWritesShareThePerUserWritesBucket(t *testing.T) {
	h, issuer := limitedServer(t)
	token := issuer.Token(uuid.New())
	path := "/api/v1/businesses/" + uuid.NewString() + "/accounts/" + uuid.NewString() + "/imports"
	// The service has no database here, so early requests end in a recovered 500; only the limiter matters.
	for i := 0; i < writeBurst+2; i++ { // +2 covers tokens refilled while the loop runs
		hit(h, "POST", path, token, "198.51.100.3:1", "")
	}
	if got := hit(h, "POST", path, token, "198.51.100.3:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("imports must be charged to the writes bucket, got %d", got)
	}
	accounts := "/api/v1/businesses/" + uuid.NewString() + "/accounts"
	if got := hit(h, "POST", accounts, token, "198.51.100.3:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("account creation shares the same bucket, got %d", got)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/httpx/ ./internal/server/ -run 'WriteErrorDetails|EveryBusinessRoute|LedgerWrites' -v`
Expected: FAIL (`undefined: WriteErrorDetails`, `ledger.NewService` import unused or route count 7, `Deps.Ledger` unknown).

- [ ] **Step 3: Add `WriteErrorDetails`**

In `internal/httpx/response.go`, add a field to `errorDetail` and a function:

```go
type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
	RequestID string `json:"request_id"`
}

// WriteErrorDetails is WriteError plus a structured details object (for example row-level CSV errors).
// details must contain only fixed, caller-safe text.
func WriteErrorDetails(w http.ResponseWriter, r *http.Request, status int, code, message string, details any) {
	writeBody(w, status, errorBody{Error: errorDetail{
		Code:      code,
		Message:   message,
		Details:   details,
		RequestID: RequestIDFrom(r.Context()),
	}})
}
```

- [ ] **Step 4: Make `business.Routes` accept mounts**

In `internal/business/handlers.go`, change the signature and the `{business_id}` route:

```go
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, mounts ...func(chi.Router)) func(chi.Router) {
```

and inside `r.Route("/{business_id}", func(r chi.Router) { ... })`, after the last existing route line (`r.With(req(authz.RemoveMember)).Delete(...)`), add:

```go
			for _, mount := range mounts {
				mount(r)
			}
```

Add to the doc comment: `Each mount registers more routes under /{business_id}; they must wrap their handlers in authz.Require themselves.`

- [ ] **Step 5: Write the ledger handlers**

```go
// internal/ledger/handlers.go
package ledger

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// importReadTimeout replaces the server-wide 15s ReadTimeout for one upload, so a 5 MiB file on a
// slow phone connection can finish. The body is still capped at csvingest.MaxFileBytes.
const importReadTimeout = 90 * time.Second

type handlers struct {
	svc     *Service
	auditor audit.Execer
	logger  *slog.Logger
}

// attempt describes a state-changing action for the denied audit row: ids and the action name only.
type attempt struct {
	action     authz.Action
	entityType string
	entityID   string
}

// Routes returns the ledger routes to mount under /businesses/{business_id}. Every route is wrapped in
// authz.Require, which authorizes the reads (the service does no authorization for reads) and
// writes the denied audit row for state-changing methods.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router) {
	if auditor == nil {
		panic("ledger.Routes: auditor is required (denied writes must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.With(req(authz.CreateFinancialAccount)).Post("/accounts", h.createAccount)
		r.With(req(authz.ViewTransactions)).Get("/accounts", h.listAccounts)
		r.With(req(authz.ImportTransactions)).Post("/accounts/{account_id}/imports", h.importCSV)
		r.With(req(authz.ViewTransactions)).Get("/transactions", h.listTransactions)
		r.With(req(authz.ViewTransactions)).Get("/transactions/{transaction_id}", h.getTransaction)
	}
}

type createAccountBody struct {
	Name           string       `json:"name"`
	Kind           string       `json:"kind"`
	OpeningBalance *money.Money `json:"opening_balance"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	return Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

func (h *handlers) createAccount(w http.ResponseWriter, r *http.Request) {
	var body createAccountBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	opening := money.Kobo(0)
	if body.OpeningBalance != nil {
		if body.OpeningBalance.Currency != money.CurrencyNGN {
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Only NGN accounts are supported.")
			return
		}
		opening = money.Kobo(body.OpeningBalance.Amount)
	}
	acct, err := h.svc.CreateAccount(r.Context(), h.caller(r), h.businessID(r), body.Name, body.Kind, opening)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.CreateFinancialAccount, "financial_account", ""})
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, acct)
}

func (h *handlers) listAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.svc.ListAccounts(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, accounts)
}

func csvContentType(header string) bool {
	mediaType, _, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}
	switch mediaType {
	case "text/csv", "application/csv", "application/vnd.ms-excel", "text/plain":
		return true
	}
	return false
}

func (h *handlers) importCSV(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	if !csvContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "Upload the statement as a CSV file (Content-Type: text/csv).")
		return
	}
	if r.ContentLength > csvingest.MaxFileBytes {
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
		return
	}
	// The server-wide read timeout is shorter than a slow upload needs. An unsupported writer is ignored.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(importReadTimeout))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, csvingest.MaxFileBytes))
	if err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	result, err := h.svc.ImportCSV(r.Context(), h.caller(r), h.businessID(r), accountID, data)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.ImportTransactions, "financial_account", accountID.String()})
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, result)
}

func (h *handlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	limit := DefaultPageSize
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			h.fail(w, r, ErrInvalidLimit, nil)
			return
		}
		limit = n
	}
	var accountID *uuid.UUID
	if raw := query.Get("account_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "account_id must be a valid id.")
			return
		}
		accountID = &id
	}
	page, err := h.svc.ListTransactions(r.Context(), h.businessID(r), accountID, limit, query.Get("cursor"))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, page)
}

func (h *handlers) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "transaction_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	tx, err := h.svc.GetTransaction(r.Context(), h.businessID(r), id)
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, tx)
}

// fail maps every service sentinel to a fixed envelope. A caller who lost a concurrent race
// (membership removed or role lowered after the middleware check) lands in ErrForbidden or
// ErrNoMembership here; only ErrForbidden is audited as denied.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error, a *attempt) {
	var rejected *RejectedError
	switch {
	case errors.As(err, &rejected):
		httpx.WriteErrorDetails(w, r, http.StatusUnprocessableEntity, "unprocessable",
			"The file could not be imported and nothing was saved. Fix the listed rows and upload it again.",
			map[string]any{"rows": rejected.Errors, "truncated": rejected.Truncated})
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		notFound(w, r)
	case errors.Is(err, ErrForbidden):
		if a != nil {
			h.auditDenied(r, a)
		}
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrInvalidAccount):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Account name must be 1 to 80 characters, the kind must be bank, cash or wallet, and the opening balance must be within 100 billion naira.")
	case errors.Is(err, ErrAccountExists):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "An account with this name already exists.")
	case errors.Is(err, ErrAccountLimit):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "A business can have at most 20 accounts.")
	case errors.Is(err, ErrInvalidCursor):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "The cursor is not valid. Start again from the first page.")
	case errors.Is(err, ErrInvalidLimit):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "limit must be a whole number from 1 to 100.")
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", "5")
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Other imports are in progress. Wait a moment and try again.")
	default:
		h.logger.Error("request failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
}

// auditDenied records the denial outside the rolled-back service transaction. A failed write is
// logged and never changes the response.
func (h *handlers) auditDenied(r *http.Request, a *attempt) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		return
	}
	businessID := h.businessID(r)
	if err := audit.WriteDetached(r.Context(), h.auditor, audit.Event{
		BusinessID: &businessID, UserID: &userID, EntityType: a.entityType, EntityID: a.entityID,
		Action: string(a.action), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
	}); err != nil {
		h.logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
}
```

- [ ] **Step 6: Wire the server and main**

In `internal/server/server.go`: add `"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"` to the imports, add `Ledger *ledger.Service` to `Deps` (after `Businesses`), and replace the businesses mount line with:

```go
			var mounts []func(chi.Router)
			if deps.Ledger != nil {
				mounts = append(mounts, ledger.Routes(deps.Ledger, deps.Businesses, deps.Auditor, deps.Logger))
			}
			api.Route("/businesses", business.Routes(deps.Businesses, deps.Businesses, deps.Auditor, deps.Logger, mounts...))
```

In `cmd/api/main.go`, add `Ledger: ledger.NewService(pool),` to the `server.Deps` literal (and the `ledger` import).

- [ ] **Step 7: Run to verify pass**

Run: `gofmt -l . && go vet ./... && go build ./... && go test ./internal/httpx/ ./internal/business/ ./internal/server/ ./cmd/... -v`
Expected: all PASS, including the 12-route gating walk (every new `{business_id}` route returns 401 anonymous and the uniform 404 to a stranger) and the mutation proof `TestRouteGatingTestCatchesAnUngatedRoute`. If `http.NewResponseController` returns an error under `httptest`, it is ignored by design.

- [ ] **Step 8: Commit**

```bash
git add internal/ledger internal/httpx internal/business internal/server cmd
git commit -m "feat(ledger): expose accounts, imports and transactions"
```

---

### Task 10: End-to-end isolation, hostile-upload and documentation pass

**Files:**
- Create: `internal/server/ledger_integration_test.go`
- Modify: `docs/MASTER_ARCHITECTURE.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `TODO.md`

**Interfaces:**
- Consumes: the whole stack through `setup(t)`, `client`, `createBusiness`, `addMember`, `apiBase` from `internal/server/integration_test.go`.
- Produces: the end-to-end proof for Review Focus 2 to 5, and the documented CSV contract.

- [ ] **Step 1: Write the end-to-end tests**

```go
// internal/server/ledger_integration_test.go
package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

const gtbStatement = "Trans Date,Narration,Debit,Credit,Balance\n" +
	"05/01/2026,POS SETTLEMENT 0501,0.00,\"1,250,000.50\",\"1,250,000.50\"\n" +
	"06/01/2026,NIP TRANSFER TO ADE STAFF SALARY JAN,\"450,000.00\",0.00,\"800,000.50\"\n" +
	"13/01/2026,MTN AIRTIME 08031234567,500.00,,\"799,500.50\"\n"

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code    string          `json:"code"`
		Details json.RawMessage `json:"details"`
	} `json:"error"`
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("bad envelope %q: %v", rec.Body.String(), err)
	}
	return env
}

func createAccount(t *testing.T, c *client, biz, name string) string {
	t.Helper()
	rec := c.do("POST", apiBase+"/"+biz+"/accounts", map[string]any{
		"name": name, "kind": "bank", "opening_balance": map[string]any{"amount": 0, "currency": "NGN"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create account = %d %s", rec.Code, rec.Body.String())
	}
	var acct struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &acct); err != nil || acct.ID == "" {
		t.Fatalf("account response: %v", rec.Body.String())
	}
	return acct.ID
}

func upload(c *client, biz, acct, contentType string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", apiBase+"/"+biz+"/accounts/"+acct+"/imports", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func importOK(t *testing.T, c *client, biz, acct, csv string) map[string]any {
	t.Helper()
	rec := upload(c, biz, acct, "text/csv", []byte(csv))
	if rec.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImportEndToEndAndIdempotentReimport(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "GTBank Main")

	first := importOK(t, owner, biz, acct, gtbStatement)
	if first["rows_inserted"].(float64) != 3 || first["rows_duplicate"].(float64) != 0 {
		t.Fatalf("first import %v", first)
	}
	wantBalance := float64(125000050 - 45000000 - 50000)
	if first["balance"].(map[string]any)["amount"].(float64) != wantBalance {
		t.Fatalf("balance %v, want %v", first["balance"], wantBalance)
	}
	second := importOK(t, owner, biz, acct, gtbStatement)
	if second["rows_inserted"].(float64) != 0 || second["rows_duplicate"].(float64) != 3 {
		t.Fatalf("re-import %v", second)
	}
	if second["balance"].(map[string]any)["amount"].(float64) != wantBalance {
		t.Fatalf("balance moved on re-import: %v", second["balance"])
	}
	if n := hn.count(`SELECT count(*) FROM transactions WHERE business_id = $1`, biz); n != 3 {
		t.Fatalf("rows = %d", n)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'import_transactions' AND result = 'allowed'`, biz); n != 2 {
		t.Fatalf("allowed import audit rows = %d, want 2", n)
	}
}

func TestStrangerCannotTouchTheLedger(t *testing.T) {
	hn := setup(t)
	owner, stranger := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	importOK(t, owner, biz, acct, gtbStatement)
	missing := uuid.NewString()
	auditBefore := hn.count(`SELECT count(*) FROM audit_events`)
	txnBefore := hn.count(`SELECT count(*) FROM transactions`)

	for _, base := range []string{biz, missing, "not-a-uuid"} {
		responses := []*httptest.ResponseRecorder{
			stranger.do("GET", apiBase+"/"+base+"/accounts", nil),
			stranger.do("POST", apiBase+"/"+base+"/accounts", map[string]any{"name": "x", "kind": "bank"}),
			stranger.do("GET", apiBase+"/"+base+"/transactions", nil),
			stranger.do("GET", apiBase+"/"+base+"/transactions/"+uuid.NewString(), nil),
			upload(stranger, base, acct, "text/csv", []byte(gtbStatement)),
		}
		for i, rec := range responses {
			if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
				t.Errorf("base %s call %d = %d %s, want the uniform 404", base, i, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "GTBank") || strings.Contains(rec.Body.String(), "POS SETTLEMENT") {
				t.Errorf("stranger response leaked ledger data: %s", rec.Body.String())
			}
		}
	}
	if hn.count(`SELECT count(*) FROM audit_events`) != auditBefore || hn.count(`SELECT count(*) FROM transactions`) != txnBefore {
		t.Fatal("stranger probing changed state or wrote audit rows")
	}
}

func TestViewerAndAccountantRolesOnTheLedger(t *testing.T) {
	hn := setup(t)
	owner, viewer, accountant := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")
	addMember(t, owner, biz, accountant, "accountant")
	acct := createAccount(t, owner, biz, "Main")
	importOK(t, owner, biz, acct, gtbStatement)

	for _, path := range []string{"/accounts", "/transactions"} {
		if rec := viewer.do("GET", apiBase+"/"+biz+path, nil); rec.Code != http.StatusOK {
			t.Errorf("viewer GET %s = %d", path, rec.Code)
		}
	}
	denied := func() int {
		return hn.count(`SELECT count(*) FROM audit_events WHERE result = 'denied' AND business_id = $1 AND user_id = $2`, biz, viewer.userID)
	}
	before := denied()
	if rec := upload(viewer, biz, acct, "text/csv", []byte(gtbStatement)); rec.Code != http.StatusForbidden {
		t.Errorf("viewer import = %d, want 403", rec.Code)
	}
	if rec := viewer.do("POST", apiBase+"/"+biz+"/accounts", map[string]any{"name": "Sneaky", "kind": "bank"}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer create account = %d, want 403", rec.Code)
	}
	if got := denied(); got != before+2 {
		t.Errorf("denied audit rows = %d, want %d", got, before+2)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND user_id = $2 AND action IN ('import_transactions','create_financial_account') AND result = 'denied'`, biz, viewer.userID); n != 2 {
		t.Errorf("denied rows carry the action names: %d", n)
	}
	other := createAccount(t, accountant, biz, "Accountant account")
	if rec := upload(accountant, biz, other, "text/csv", []byte(gtbStatement)); rec.Code != http.StatusCreated {
		t.Errorf("accountant import = %d %s", rec.Code, rec.Body.String())
	}
}

func TestCrossTenantIsolation(t *testing.T) {
	hn := setup(t)
	a, b := hn.newClient(), hn.newClient()
	bizA, bizB := createBusiness(t, a), createBusiness(t, b)
	acctA, acctB := createAccount(t, a, bizA, "A account"), createAccount(t, b, bizB, "B account")
	importOK(t, a, bizA, acctA, gtbStatement)

	var txA struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	listA := a.do("GET", apiBase+"/"+bizA+"/transactions?limit=1", nil)
	if err := json.Unmarshal(decodeEnvelope(t, listA).Data, &txA); err != nil || len(txA.Items) != 1 || txA.NextCursor == nil {
		t.Fatalf("setup: %s", listA.Body.String())
	}

	// B imports into A's account id through B's own business path.
	if rec := upload(b, bizB, acctA, "text/csv", []byte(gtbStatement)); rec.Code != http.StatusNotFound {
		t.Errorf("import into a foreign account = %d, want 404", rec.Code)
	}
	// B reads A's transaction through B's path.
	if rec := b.do("GET", apiBase+"/"+bizB+"/transactions/"+txA.Items[0].ID, nil); rec.Code != http.StatusNotFound {
		t.Errorf("foreign transaction id = %d, want 404", rec.Code)
	}
	// B replays A's cursor and A's account filter on B's own ledger.
	for _, q := range []string{"?cursor=" + *txA.NextCursor, "?account_id=" + acctA, "?account_id=" + acctA + "&cursor=" + *txA.NextCursor} {
		rec := b.do("GET", apiBase+"/"+bizB+"/transactions"+q, nil)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "POS SETTLEMENT") {
			t.Errorf("query %s leaked or failed: %d %s", q, rec.Code, rec.Body.String())
		}
	}
	if n := hn.count(`SELECT count(*) FROM transactions WHERE business_id = $1`, bizB); n != 0 {
		t.Fatalf("business B ended up with %d rows", n)
	}
	if n := hn.count(`SELECT count(*) FROM transactions WHERE business_id = $1`, bizA); n != 3 {
		t.Fatalf("business A's data changed: %d rows", n)
	}
	if rec := b.do("GET", apiBase+"/"+bizB+"/accounts", nil); strings.Contains(rec.Body.String(), "A account") || !strings.Contains(rec.Body.String(), "B account") {
		t.Errorf("account list crossed tenants: %s", rec.Body.String())
	}
	_ = acctB
}

func TestImportRejectionIsRowLevelAndAtomic(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	bad := "Date,Narration,Amount\n05/01/2026,good,100\n31/02/2026,bad date,5\n06/01/2026,bad amount,1e3\n"
	auditBefore := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1`, biz)
	rec := upload(owner, biz, acct, "text/csv", []byte(bad))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	env := decodeEnvelope(t, rec)
	var details struct {
		Rows []struct {
			Line   int    `json:"line"`
			Column string `json:"column"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"rows"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal(env.Error.Details, &details); err != nil || len(details.Rows) != 2 {
		t.Fatalf("details %s: %v", env.Error.Details, err)
	}
	if details.Rows[0].Line != 3 || details.Rows[0].Code != "invalid_date" || details.Rows[1].Line != 4 || details.Rows[1].Detail != "exponent_not_allowed" {
		t.Fatalf("row errors %+v", details.Rows)
	}
	for _, leak := range []string{"pgx", "SQLSTATE", ".go:", "goroutine"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("response leaks %q: %s", leak, rec.Body.String())
		}
	}
	if hn.count(`SELECT count(*) FROM transactions`) != 0 || hn.count(`SELECT count(*) FROM imports`) != 0 {
		t.Fatal("a rejected file left data behind")
	}
	if hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1`, biz) != auditBefore {
		t.Fatal("a rejected file wrote an audit row")
	}
}

func TestOversizedUploadIs413AndWrongTypeIs415(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	big := bytes.Repeat([]byte("a"), 5<<20+1)
	if rec := upload(owner, biz, acct, "text/csv", big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("5 MiB + 1 byte = %d, want 413", rec.Code)
	}
	if rec := upload(owner, biz, acct, "application/json", []byte(gtbStatement)); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("JSON content type = %d, want 415", rec.Code)
	}
	if rec := upload(owner, biz, acct, "", []byte(gtbStatement)); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("missing content type = %d, want 415", rec.Code)
	}
	if rec := upload(owner, biz, "not-a-uuid", "text/csv", []byte(gtbStatement)); rec.Code != http.StatusNotFound {
		t.Errorf("malformed account id = %d, want 404", rec.Code)
	}
	if hn.count(`SELECT count(*) FROM transactions`) != 0 {
		t.Fatal("rejected uploads stored rows")
	}
}

func TestHostileUploadsNeverReturn5xx(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	hostile := map[string][]byte{
		"empty":         nil,
		"utf16":         append([]byte{0xFF, 0xFE}, []byte("D\x00a\x00t\x00e\x00")...),
		"binary":        append([]byte("Date,Narration,Amount\n05/01/2026,a"), 0x00, 0x01, 0xFF),
		"latin1":        []byte("Date,Narration,Amount\n05/01/2026,caf\xe9,5\n"),
		"semicolons":    []byte("Date;Narration;Amount\n05/01/2026;x;5\n"),
		"huge row":      []byte("Date,Narration,Amount\n05/01/2026," + strings.Repeat("A", 100_000) + ",5\n"),
		"overflow":      []byte("Date,Narration,Amount\n05/01/2026,x,92233720368547758080\n"),
		"exponent":      []byte("Date,Narration,Amount\n05/01/2026,x,1e3\n"),
		"negative zero": []byte("Date,Narration,Amount\n05/01/2026,x,-0.00\n"),
		"month first":   []byte("Date,Narration,Amount\n01/13/2026,x,5\n"),
		"null byte csv": []byte("\x00\x00\x00"),
	}
	for name, body := range hostile {
		rec := upload(owner, biz, acct, "text/csv", body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s, want 422", name, rec.Code, rec.Body.String())
		}
	}
	if hn.count(`SELECT count(*) FROM transactions`) != 0 {
		t.Fatal("hostile uploads stored rows")
	}
}

func TestConcurrentIdenticalUploadsOverHTTP(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	var sb strings.Builder
	sb.WriteString("Date,Narration,Amount\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "%02d/01/2026,row %d,%d\n", 1+i%28, i, 100+i)
	}
	var wg sync.WaitGroup
	codes := make([]int, 3)
	start := make(chan struct{})
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i] = upload(owner, biz, acct, "text/csv", []byte(sb.String())).Code
		}(i)
	}
	close(start)
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusCreated {
			t.Errorf("upload %d = %d", i, code)
		}
	}
	if n := hn.count(`SELECT count(*) FROM transactions WHERE business_id = $1`, biz); n != 100 {
		t.Fatalf("rows = %d, want 100", n)
	}
}

func TestTransactionPaginationOverHTTP(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	var sb strings.Builder
	sb.WriteString("Date,Narration,Amount\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&sb, "%02d/01/2026,row %d,%d\n", 1+i%28, i, 100+i)
	}
	importOK(t, owner, biz, acct, sb.String())

	type page struct {
		Items      []map[string]any `json:"items"`
		NextCursor *string          `json:"next_cursor"`
	}
	total, cursor, sizes := 0, "", []int{}
	for {
		path := apiBase + "/" + biz + "/transactions"
		if cursor != "" {
			path += "?cursor=" + cursor
		}
		rec := owner.do("GET", path, nil)
		var p page
		if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &p); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		sizes = append(sizes, len(p.Items))
		total += len(p.Items)
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if total != 60 || fmt.Sprint(sizes) != "[25 25 10]" {
		t.Fatalf("pages %v total %d (default page size is 25)", sizes, total)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=abc", "?cursor=garbage", "?account_id=nope"} {
		if rec := owner.do("GET", apiBase+"/"+biz+"/transactions"+q, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("query %s = %d, want 400", q, rec.Code)
		}
	}
}

func TestAccountValidationOverHTTP(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	_ = hn
	cases := map[string]struct {
		body any
		want int
	}{
		"unknown field":   {map[string]any{"name": "x", "kind": "bank", "admin": true}, http.StatusBadRequest},
		"float opening":   {json.RawMessage(`{"name":"x","kind":"bank","opening_balance":{"amount":1.5,"currency":"NGN"}}`), http.StatusBadRequest},
		"exponent number": {json.RawMessage(`{"name":"x","kind":"bank","opening_balance":{"amount":1e3,"currency":"NGN"}}`), http.StatusBadRequest},
		"usd":             {map[string]any{"name": "x", "kind": "bank", "opening_balance": map[string]any{"amount": 0, "currency": "USD"}}, http.StatusUnprocessableEntity},
		"bad kind":        {map[string]any{"name": "x", "kind": "crypto"}, http.StatusUnprocessableEntity},
		"empty name":      {map[string]any{"name": "  ", "kind": "bank"}, http.StatusUnprocessableEntity},
	}
	for name, tc := range cases {
		var rec *httptest.ResponseRecorder
		if raw, ok := tc.body.(json.RawMessage); ok {
			rec = owner.raw("POST", apiBase+"/"+biz+"/accounts", bytes.NewReader(raw))
		} else {
			rec = owner.do("POST", apiBase+"/"+biz+"/accounts", tc.body)
		}
		if rec.Code != tc.want {
			t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body.String(), tc.want)
		}
	}
}
```

- [ ] **Step 2: Run to verify behaviour**

Run: `go test ./internal/server/ -run 'Import|Stranger|ViewerAndAccountant|CrossTenant|Oversized|Hostile|Concurrent|Pagination|AccountValidation' -v`
Expected: PASS (the implementation exists; any failure is a real defect to fix in the owning task's code, not in the test). Then run the full suite: `go vet ./... && go test -count=1 ./...` and `go test ./internal/server/ ./internal/ledger/ -count=5` once to look for flakiness (the Windows/Docker parallel flake in TODO.md is known; capture the failing test name if it recurs).

- [ ] **Step 3: Document the contract and decisions**

In `docs/MASTER_ARCHITECTURE.md`:
- In the section 11 "Endpoint groups (MVP)" block, replace the `Transactions: GET, GET{id}               (read-only in MVP)` line with these lines:

```text
Accounts:      GET, POST                  (create_financial_account)
Imports:       POST /accounts/{id}/imports (raw text/csv body, import_transactions)
Transactions:  GET, GET{id}               (read-only in MVP)
```

- Add a new subsection `### CSV import contract (M2)` at the end of section 11 (before section 12) containing: the dedupe key definition and `v1` versioning rule (Owner Decision 2), all-or-nothing behaviour, the limits (5 MiB, 10,000 rows, 50 columns, 8 KiB per record, 100 reported errors, 4 concurrent imports), the supported date and amount grammars, the `date_order_unconfirmed` warning, the 422 `error.details.rows` shape, and the formula-injection rule for any future export (prefix cells starting `=`, `+`, `-`, `@`, tab or carriage return with a single quote).

Update `CHANGELOG.md` with a dated entry listing: money package, ledger schema, CSV parser, categorizer, ledger service and routes, `httpx.WriteErrorDetails`, variadic `business.Routes` mounts, matrix now 30 actions, no new dependencies. Update `PROJECT_STATUS.md`: M2 state, what was verified (list the exact commands run and results), and what was NOT verified (real bank CSVs, Neon, the pgx array encoding if a fallback was needed, Render read timeouts for large uploads, the whole-branch reviewer pass if not yet run). Update `TODO.md`: tick the Owner Decisions that were answered; add open items: account rename and soft delete endpoints, import history listing (`GET /imports`), per-user rate limit weight by bytes, real bank samples and header aliases, status/pending column rule, footer-row handling, narration edit dedupe limitation, exports must neutralise formula cells, optional Supabase Storage retention of uploaded files.

- [ ] **Step 4: Whole-branch review gate**

Before merge, a separate reviewer agent (no stake in the code) runs a hostile code review and an adversarial security pass over the branch, focused on: authz ordering on every new route, tenant scoping on every query, the import transaction boundaries, parser misreads, resource limits, and error text. Append each confirmed finding to `docs/SECURITY_LOG.md` with its root cause and fix, and state whether a standing rule would have prevented it. This step is a gate, not a deliverable of this plan's tasks.

- [ ] **Step 5: Commit**

```bash
git add internal/server docs CHANGELOG.md PROJECT_STATUS.md TODO.md
git commit -m "test(ledger): prove isolation and hostile upload handling"
```

(If documentation and tests are committed separately, use `docs: record M2 contract and status` for the second commit, per the rule that unrelated changes are not mixed.)

---

## Self-Review

**Spec coverage** (roadmap M2 and the milestone brief):
- Migrations `financial_accounts`, `transactions` with a unique provider+account+id constraint and hash ids for CSV rows: Task 3 (`source`, `external_id`) and Task 4 (key).
- `Money` type with parse and format helpers: Task 2.
- Nigerian-format parser with row-level errors: Tasks 2, 4, 5 (amounts, `₦`, DD/MM/YYYY, split debit/credit, messy narrations, hostile list: huge file, huge row, binary, BOM, CRLF/LF, quoted newlines, duplicate/missing header, wrong delimiter, non-UTF-8, negative zero, exponent, int64 overflow all appear in Task 5's hostile table).
- Rule-based versioned categorizer: Task 6.
- Cursor pagination: Task 7 (service) and Task 10 (HTTP).
- Exit criteria, golden-file CSV tests: Task 5 (three fixtures with explicit expected rows); re-import idempotency: Task 8 and Task 10.
- Authorization: Task 1 (the only new matrix change, flagged), 404/403/denied-row behaviour via `authz.Require` in Task 9, proved in Task 10; audit inside the transaction: Task 7 and 8 (rollback test); cross-tenant: Tasks 3, 7, 8, 10; rate limiting: verified how it applies (the `api.Use(writeLimit(...))` group in `server.New` covers every non-GET under `/api/v1`) and pinned in Task 9; formula injection: stated decision, Task 5 verbatim test, Task 10 docs.
- Review Focus 2 and 3 of the roadmap: top two items here.

**Placeholder scan:** no TBD, TODO-stub, "add validation", "similar to Task N", or code-less steps. The one deliberate conditional is the pgx array-encoding fallback in Task 8 Step 4, which names the exact alternative and the test that decides it.

**Type consistency checked:** `Caller{UserID, RequestID}` (Tasks 7, 8, 9); `Account`, `Transaction`, `TransactionPage` JSON tags match what Task 10 decodes (`items`, `next_cursor`, `balance.amount`, `rows_inserted`, `rows_duplicate`); `ImportResult.Warnings` always non-nil; `csvingest.Row`/`RowError` fields used identically in Tasks 4, 5, 8; error codes in Task 5's table match the strings asserted in Task 10 (`invalid_date`, `exponent_not_allowed` as `detail` of `invalid_amount`); `RejectedError` is defined once (Task 7 `model.go`) and used by Task 8/9; `MaxAccountsPerBusiness` is defined in Task 7 and used by its own test; route count 7 to 12 matches the five new `{business_id}` routes; the slot constant `maxConcurrentImports` is defined in Task 7 `service.go` and used by Task 8's internal test.

**Items I could not verify while writing (no code was run, and `go` was not on the PATH of the shell used to write this plan):** every code block is uncompiled; pgx's encoding of `[]time.Time` to `date[]` and a nil `*uuid.UUID`/`*time.Time` to NULL; `csv.Reader.InputOffset` and `FieldPos` behaviour across quoted newlines; `http.NewResponseController` under the middleware stack in production; chi's behaviour for the variadic mount (expected to be fine because mounts run inside the existing `r.Route("/{business_id}")` closure, and the 12-route walk test will show otherwise); whether `strings.EqualFold(s[:3], "NGN")` on a non-ASCII prefix is safe (it cannot panic, only mismatch). All header aliases, fixtures and categorizer keywords are synthetic until real bank samples arrive.
