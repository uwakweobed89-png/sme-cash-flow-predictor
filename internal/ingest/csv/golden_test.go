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
