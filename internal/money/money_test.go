// internal/money/money_test.go
package money

import (
	"errors"
	"testing"
)

func TestParseNGNAcceptsNigerianForms(t *testing.T) {
	cases := map[string]Kobo{
		"1,250,000.50":  125000050,
		"1250000.5":     125000050,
		"₦1,250,000.50": 125000050,
		"NGN 500":       50000,
		"ngn500.25":     50025,
		"N1,000":        100000,
		"n.50":          50,
		".50":           50,
		"0":             0,
		"0.00":          0,
		"-0.00":         0,
		"-0":            0,
		"(1,000.00)":    -100000,
		"-₦500.5":       -50050,
		"₦-500.5":       -50050,
		"−500":          -50000,
		"+75":           7500,
		"  12  ":        1200,
		string(rune(0x200b)) + "12.34" + string(rune(0xfeff)): 1234,
		"007":             700,
		"100000000000.00": MaxKobo,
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
		"":                     CodeEmpty,
		"   ":                  CodeEmpty,
		"abc":                  CodeInvalid,
		"₦":                    CodeInvalid,
		"$5":                   CodeInvalid,
		"USD 5":                CodeInvalid,
		"5.":                   CodeInvalid,
		"5.5.5":                CodeInvalid,
		"1 250":                CodeInvalid,
		"٣":                    CodeInvalid, // Arabic-Indic digit three
		"1e3":                  CodeExponent,
		"1E3":                  CodeExponent,
		"1.5e2":                CodeExponent,
		"1,25,000.00":          CodeGrouping,
		"1,2500":               CodeGrouping,
		",500":                 CodeGrouping,
		"1,,000":               CodeGrouping,
		"1250.505":             CodeDecimals,
		"1,250.500":            CodeDecimals,
		"--5":                  CodeSign,
		"(-5)":                 CodeSign,
		"-₦-5":                 CodeSign,
		"1000000000000":        CodeRange,
		"100000000000.01":      CodeRange,
		"92233720368547758.08": CodeRange,
		"99999999999999999999": CodeRange,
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
