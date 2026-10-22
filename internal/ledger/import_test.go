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
	bom := string([]byte{0xEF, 0xBB, 0xBF})
	reformatted := bom + "Value Date,Transaction Date,Details,Debit (NGN),Credit (NGN),Running Balance\r\n" +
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
	if res.Balance.Amount != (100+200+300+400+500)*100 { // CSV amounts are naira; the balance is kobo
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
	inserted, succeeded := 0, 0
	for i := range errs {
		if errors.Is(errs[i], ledger.ErrBusy) { // one running import per business
			continue
		}
		if errs[i] != nil {
			t.Fatalf("import %d failed: %v", i, errs[i])
		}
		succeeded++
		inserted += results[i].RowsInserted
	}
	if succeeded == 0 {
		t.Fatal("at least one racing import must win")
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
	succeeded := 0
	for i, err := range errs {
		if errors.Is(err, ledger.ErrBusy) { // one running import per business
			continue
		}
		if err != nil {
			t.Fatalf("import %d: %v (rows must be inserted in a fixed order to avoid deadlocks)", i, err)
		}
		succeeded++
	}
	if succeeded == 0 {
		t.Fatal("at least one racing import must win")
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 300 {
		t.Fatalf("stored %d rows, want 300", n)
	}
}

func TestRacingImportsCannotPushABalanceOutOfRange(t *testing.T) {
	s := setupImport(t)
	const margin = 70000 // kobo left below the int64 maximum; each file below adds 50000
	// The per-row CHECK would need ~920k rows to reach the ceiling, so this throwaway test database drops it.
	if _, err := s.e.pool.Exec(s.e.ctx, `
		DO $$ DECLARE c text; BEGIN
			FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'transactions'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%amount_kobo%'
			LOOP EXECUTE format('ALTER TABLE transactions DROP CONSTRAINT %I', c); END LOOP;
		END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'seed', DATE '2026-01-01', 9223372036854775807 - $3::bigint, 'seed', 'uncategorized', 'none', 1)`,
		s.biz, s.acct, margin); err != nil {
		t.Fatal(err)
	}
	// Hold each import after its balance check and before its commit, so without a per-account
	// exclusive lock both checks run before either commit.
	if _, err := s.e.pool.Exec(s.e.ctx, `
		CREATE FUNCTION slow_audit() RETURNS trigger AS $$ BEGIN PERFORM pg_sleep(0.5); RETURN NEW; END; $$ LANGUAGE plpgsql;
		CREATE TRIGGER slow_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION slow_audit()`); err != nil {
		t.Fatal(err)
	}
	file := func(tag string) string {
		var b strings.Builder
		b.WriteString("Date,Narration,Amount\n")
		for i := 0; i < 100; i++ {
			fmt.Fprintf(&b, "13/01/2026,%s %d,5.00\n", tag, i)
		}
		return b.String()
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	// Two Service values stand in for two server instances; the in-process one-import-per-business
	// guard cannot see across them, so only the database lock keeps the balance in range.
	services := []*ledger.Service{s.e.svc, ledger.NewService(s.e.pool)}
	for i, tag := range []string{"alpha", "beta"} {
		wg.Add(1)
		go func(i int, data string) {
			defer wg.Done()
			<-start
			_, errs[i] = services[i].ImportCSV(s.e.ctx, caller(s.owner), s.biz, s.acct, []byte(data))
		}(i, file(tag))
	}
	close(start)
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("exactly one of two racing imports fits under the ceiling, got %d successes: %v", succeeded, errs)
	}
	if _, err := s.e.svc.ListAccounts(s.e.ctx, s.biz); err != nil {
		t.Fatalf("the account list must keep working: %v", err)
	}
}

func TestImportsPerHourAreCapped(t *testing.T) {
	s := setupImport(t)
	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 3, MaxTransactions: 1000})
	for i := 0; i < 3; i++ {
		if _, err := s.run(t, fmt.Sprintf("Date,Narration,Amount\n13/01/2026,n%d,5\n", i)); err != nil {
			t.Fatalf("import %d: %v", i, err)
		}
	}
	_, err := s.run(t, "Date,Narration,Amount\n13/01/2026,one too many,5\n")
	if !errors.Is(err, ledger.ErrImportRateLimit) {
		t.Fatalf("want ErrImportRateLimit, got %v", err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 3 {
		t.Fatalf("a refused import stored rows: %d", n)
	}
	// Imports older than an hour stop counting.
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE imports SET created_at = now() - interval '61 minutes' WHERE business_id = $1`, s.biz); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, "Date,Narration,Amount\n13/01/2026,after the window,5\n"); err != nil {
		t.Fatalf("the window should have reopened: %v", err)
	}
}

func TestOtherBusinessesDoNotShareTheHourlyCap(t *testing.T) {
	e := newEnv(t)
	e.svc.WithLimits(ledger.Limits{ImportsPerHour: 1, MaxTransactions: 1000})
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA, acctB := e.account(t, bizA, "A"), e.account(t, bizB, "B")
	data := []byte("Date,Narration,Amount\n13/01/2026,x,5\n")
	if _, err := e.svc.ImportCSV(e.ctx, caller(a), bizA, acctA, data); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ImportCSV(e.ctx, caller(b), bizB, acctB, data); err != nil {
		t.Fatalf("business B must not be limited by business A: %v", err)
	}
}

func TestBusinessTransactionCap(t *testing.T) {
	s := setupImport(t)
	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 5})
	three := "Date,Narration,Amount\n13/01/2026,a,1\n13/01/2026,b,2\n13/01/2026,c,3\n"
	if _, err := s.run(t, three); err != nil {
		t.Fatal(err)
	}
	// Three new rows would make six; refused whole, nothing stored.
	_, err := s.run(t, "Date,Narration,Amount\n13/01/2026,d,4\n13/01/2026,e,5\n13/01/2026,f,6\n")
	if !errors.Is(err, ledger.ErrTransactionLimit) {
		t.Fatalf("want ErrTransactionLimit, got %v", err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 3 {
		t.Fatalf("rows = %d, want 3", n)
	}
	// Re-importing known rows adds nothing, so it stays allowed at the cap.
	if res, err := s.run(t, three); err != nil || res.RowsInserted != 0 {
		t.Fatalf("a pure duplicate must not trip the cap: %+v %v", res, err)
	}
	// Two more rows reach exactly the cap and are allowed.
	if _, err := s.run(t, "Date,Narration,Amount\n13/01/2026,g,7\n13/01/2026,h,8\n"); err != nil {
		t.Fatalf("exactly at the cap is allowed: %v", err)
	}
}

func TestOverCapImportIsRefusedBeforeAnyInsertAndStillCountsTowardTheHourlyCap(t *testing.T) {
	s := setupImport(t)
	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 3, MaxTransactions: 3})
	// Every statement that inserts into transactions leaves a mark, so a refusal that reached the
	// INSERT (and rolled back) would be visible even though its rows are not.
	if _, err := s.e.pool.Exec(s.e.ctx, `
		CREATE TABLE insert_probe (n int);
		CREATE FUNCTION probe() RETURNS trigger AS $$ BEGIN INSERT INTO insert_probe VALUES (1); RETURN NULL; END; $$ LANGUAGE plpgsql;
		CREATE TRIGGER probe BEFORE INSERT ON transactions FOR EACH STATEMENT EXECUTE FUNCTION probe()`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, "Date,Narration,Amount\n13/01/2026,a,1\n13/01/2026,b,2\n13/01/2026,c,3\n"); err != nil {
		t.Fatal(err)
	}
	over := "Date,Narration,Amount\n13/01/2026,d,4\n13/01/2026,e,5\n"
	for i := 0; i < 2; i++ {
		if _, err := s.run(t, over); !errors.Is(err, ledger.ErrTransactionLimit) {
			t.Fatalf("attempt %d: want ErrTransactionLimit, got %v", i, err)
		}
	}
	if n := s.e.count(t, `SELECT count(*) FROM insert_probe`); n != 1 {
		t.Fatalf("refused imports must not reach the INSERT, probe fired %d times", n)
	}
	if _, err := s.run(t, over); !errors.Is(err, ledger.ErrImportRateLimit) {
		t.Fatalf("refused attempts must count toward the hourly cap, got %v", err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz); n != 3 {
		t.Fatalf("rows = %d, want 3", n)
	}
}

func TestImportsAreIndexedByBusinessAndTime(t *testing.T) {
	e := newEnv(t)
	n := e.count(t, `SELECT count(*) FROM pg_indexes WHERE tablename = 'imports' AND indexdef LIKE '%(business_id, created_at%'`)
	if n != 1 {
		t.Fatalf("the hourly import count needs an index on (business_id, created_at), found %d", n)
	}
}

func TestDeletingAndRecreatingABusinessDoesNotResetTheUserRowCeiling(t *testing.T) {
	s := setupImport(t)
	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 1000, MaxTransactionsPerUser: 4})
	if _, err := s.run(t, "Date,Narration,Amount\n13/01/2026,a,1\n13/01/2026,b,2\n13/01/2026,c,3\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE businesses SET deleted_at = now() WHERE id = $1`, s.biz); err != nil {
		t.Fatal(err)
	}
	fresh := s.e.business(t, s.owner)
	freshAcct := s.e.account(t, fresh, "Main")
	_, err := s.e.svc.ImportCSV(s.e.ctx, caller(s.owner), fresh, freshAcct,
		[]byte("Date,Narration,Amount\n13/01/2026,d,4\n13/01/2026,e,5\n"))
	if !errors.Is(err, ledger.ErrTransactionLimit) {
		t.Fatalf("the deleted business's rows must still count: want ErrTransactionLimit, got %v", err)
	}
	if _, err := s.e.svc.ImportCSV(s.e.ctx, caller(s.owner), fresh, freshAcct,
		[]byte("Date,Narration,Amount\n13/01/2026,d,4\n")); err != nil {
		t.Fatalf("exactly at the ceiling is allowed: %v", err)
	}
	other := uuid.New()
	otherBiz := s.e.business(t, other)
	if _, err := s.e.svc.ImportCSV(s.e.ctx, caller(other), otherBiz, s.e.account(t, otherBiz, "Main"),
		[]byte("Date,Narration,Amount\n13/01/2026,x,1\n")); err != nil {
		t.Fatalf("another user must not share the ceiling: %v", err)
	}
}
