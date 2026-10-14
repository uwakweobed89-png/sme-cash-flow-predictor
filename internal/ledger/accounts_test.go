// internal/ledger/accounts_test.go
package ledger_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

func ledgerKobo(v int64) money.Kobo { return money.Kobo(v) }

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
		{"", "bank", 0}, {"   ", "bank", 0}, {strings.Repeat("a", 81), "bank", 0},
		{"ok", "crypto", 0}, {"bad" + string(rune(0)) + "name", "bank", 0}, {"line\nbreak", "bank", 0},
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
