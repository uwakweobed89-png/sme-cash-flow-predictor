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
		"05/01/2026 13:30 PM", "05/01/2026 10:75",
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
