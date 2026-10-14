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
	created := 0
	for i, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusTooManyRequests: // one running import per business
		default:
			t.Errorf("upload %d = %d", i, code)
		}
	}
	if created == 0 {
		t.Error("at least one racing upload must win")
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
