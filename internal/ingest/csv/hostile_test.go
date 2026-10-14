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
		{"latin1 bytes", append([]byte("Date,Narration,Amount\n05/01/2026,caf"), 0xE9, ',', '5', '\n'), "not_utf8"},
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
	const alphabet = ",\n\"0123456789/-.DateNarrationAmount ()"
	for i := 0; i < 200; i++ {
		// Printable noise with CSV punctuation: still never a panic, and any OK result must be internally consistent.
		var b strings.Builder
		for j := 0; j < 300; j++ {
			b.WriteString(fmt.Sprintf("%c", alphabet[rng.Intn(len(alphabet))]))
		}
		res := parse([]byte(b.String()))
		if res.OK() && len(res.Rows) == 0 {
			t.Fatal("OK result with no rows")
		}
	}
}
