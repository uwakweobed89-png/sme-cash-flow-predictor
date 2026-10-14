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
		"duplicate header":     {csvOf("Date,Date,Narration,Amount", "05/01/2026,05/01/2026,x,5"), "duplicate_header"},
		"missing narration":    {csvOf("Date,Amount", "05/01/2026,5"), "missing_header"},
		"missing date":         {csvOf("Narration,Amount", "x,5"), "missing_header"},
		"missing amount":       {csvOf("Date,Narration", "05/01/2026,x"), "missing_header"},
		"debit without credit": {csvOf("Date,Narration,Debit", "05/01/2026,x,5"), "missing_header"},
		"ambiguous amounts":    {csvOf("Date,Narration,Amount,Debit,Credit", "05/01/2026,x,5,,"), "ambiguous_amount_columns"},
		"header only":          {csvOf("Date,Narration,Amount"), "no_data_rows"},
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
	res := parse(csvOf("Date,Narration,Amount", "05/01/2026,\"a"+string(rune(0x202E))+"b"+string(rune(0x200B))+"c\",5"))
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

func TestSingleAmountColumnWithDirectionColumnIsRejected(t *testing.T) {
	cases := map[string]string{
		"dr/cr":            "Date,Narration,Amount,DR/CR,Balance\n06/01/2026,NIP TRANSFER TO SUPPLIER,\"9,000.00\",DR,5\n",
		"type":             "Transaction Date,Description,Amount,Type\n06/01/2026,RENT PAYMENT,\"500,000.00\",Debit\n",
		"transaction type": "Date,Narration,Amount,Transaction Type\n06/01/2026,x,5,CR\n",
		"cr/dr":            "Date,Narration,Amount,CR/DR\n06/01/2026,x,5,CR\n",
		"debit/credit":     "Date,Narration,Amount,Debit/Credit\n06/01/2026,x,5,Debit\n",
	}
	for name, data := range cases {
		res := parse([]byte(data))
		if res.OK() || len(res.Errors) == 0 || res.Errors[0].Code != "ambiguous_direction_column" {
			t.Errorf("%s: want ambiguous_direction_column, got ok=%v %+v", name, res.OK(), res.Errors)
		}
	}
	// A split Debit and Credit file is unaffected, and so is a signed Amount file with unrelated columns.
	if res := parse([]byte("Date,Narration,Debit,Credit,Balance\n06/01/2026,x,5,,10\n")); !res.OK() {
		t.Errorf("split columns must still parse: %+v", res.Errors)
	}
	if res := parse([]byte("Date,Narration,Amount,Branch\n06/01/2026,x,-5,Yaba\n")); !res.OK() {
		t.Errorf("unrelated extra columns must still parse: %+v", res.Errors)
	}
}

func TestBalanceAndTotalRowsAreRejectedNotImported(t *testing.T) {
	for _, narration := range []string{"Balance B/F", "BALANCE BROUGHT FORWARD", "Closing Balance", "Opening balance", "Balance C/F", "Total", "TOTAL DEBITS"} {
		res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026," + narration + ",,\"2,000.00\"\n"))
		if res.OK() || res.Errors[0].Code != "balance_row" {
			t.Errorf("%q: want balance_row, got ok=%v %+v", narration, res.OK(), res.Errors)
		}
	}
	for _, narration := range []string{"POS balance enquiry fee", "Totally Fresh Foods", "Transfer from Brother"} {
		if res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026," + narration + ",,\"2,000.00\"\n")); !res.OK() {
			t.Errorf("%q is an ordinary narration: %+v", narration, res.Errors)
		}
	}
}

func TestTruncatedOnlyWhenAnErrorWasActuallyDropped(t *testing.T) {
	build := func(n int) Result {
		lines := []string{"Date,Narration,Amount"}
		for i := 0; i < n; i++ {
			lines = append(lines, "99/99/2026,bad,5")
		}
		return parse(csvOf(lines...))
	}
	if res := build(100); len(res.Errors) != 100 || res.Truncated {
		t.Errorf("exactly 100 errors: got %d truncated=%v", len(res.Errors), res.Truncated)
	}
	if res := build(101); len(res.Errors) != 100 || !res.Truncated {
		t.Errorf("101 errors: got %d truncated=%v", len(res.Errors), res.Truncated)
	}
}

func TestDirectionColumnsAreCaughtByNameVariantsAndByValues(t *testing.T) {
	headers := []string{"Tran Type", "TRAN_TYPE", "PART_TRAN_TYPE", "Entry", "Entry Type", "DrCr", "DRCR",
		"Debit/Credit Indicator", "Cr/Dr Indicator", "D/C Flag", "Dr/Cr Flag", "Transaction Indicator",
		"Posting Type", "Debit or Credit", "Mode", "Movement", "", "Something Unforeseen"}
	for _, header := range headers {
		data := "Date,Narration,Amount," + header + "\n06/01/2026,RENT PAYMENT,\"500,000.00\",D\n07/01/2026,SALES,\"1,000.00\",CR\n"
		res := parse([]byte(data))
		if res.OK() || res.Errors[0].Code != "ambiguous_direction_column" {
			t.Errorf("header %q: want ambiguous_direction_column, got ok=%v %+v", header, res.OK(), res.Errors)
		}
	}
	// A column of channel values is not a direction column, and a split-column file never trips the check.
	if res := parse([]byte("Date,Narration,Amount,Channel\n06/01/2026,x,-5,POS\n07/01/2026,y,6,Transfer\n")); !res.OK() {
		t.Errorf("channel values must parse: %+v", res.Errors)
	}
	if res := parse([]byte("Date,Narration,Debit,Credit,Flag\n06/01/2026,x,5,,D\n")); !res.OK() {
		t.Errorf("split columns do not need a direction marker: %+v", res.Errors)
	}
	// A Type column holding words other than debit or credit is allowed with a signed Amount.
	if res := parse([]byte("Date,Narration,Amount,Type\n06/01/2026,x,-5,POS\n")); !res.OK() {
		t.Errorf("a Type column with channel values must parse: %+v", res.Errors)
	}
}

func TestBalanceRowAbbreviationsAreRejected(t *testing.T) {
	for _, narration := range []string{"BAL B/F", "Bal B/F", "Opening Bal", "OPENING BAL.", "Closing Bal", "Balance Brought Fwd",
		"Brought Fwd", "Bal. C/F", "B/F", "B/FWD", "Balance Forward", "Grand Total", "Sub Total", "Subtotal",
		"Total Debit/Credit", "Total Lodgement(s)", "Opening balance as at 01/01/2026", "Closing Balance"} {
		res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026,\"" + narration + "\",,\"2,000.00\"\n"))
		if res.OK() || res.Errors[0].Code != "balance_row" {
			t.Errorf("%q: want balance_row, got ok=%v %+v", narration, res.OK(), res.Errors)
		}
	}
}

func TestBalanceLikeWordsInRealNarrationsAreNotRejected(t *testing.T) {
	for _, narration := range []string{"Balance CFAO Motors payment", "BALANCE B FOODS LTD", "Balance BF Suites hotel",
		"Opening balance for new shop stock", "Brought forward invoice 123 settlement", "Totally Fresh Foods", "POS balance enquiry fee"} {
		res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026,\"" + narration + "\",,\"2,000.00\"\n"))
		if !res.OK() {
			t.Errorf("%q is an ordinary narration: %+v", narration, res.Errors)
		}
	}
}
