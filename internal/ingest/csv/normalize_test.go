// internal/ingest/csv/normalize_test.go
package csvingest

import "testing"

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"  POS   WITHDRAWAL  ":                  "POS WITHDRAWAL",
		"TRF FROM\nADE OKON\r\nINV 12":          "TRF FROM ADE OKON INV 12",
		"tab\tseparated":                        "tab separated",
		"line sep para":                         "line sep para",
		"zero​width":                            "zero width",
		"rlo‮evil‬":                             "rlo evil",
		"isolate⁦x⁩":                            "isolate x",
		"bom" + string(rune(0xFEFF)) + "inside": "bom inside",
		"₦ deposit":                             "₦ deposit",
		"":                                      "",
		"=HYPERLINK(\"http://x\",\"c\")":        "=HYPERLINK(\"http://x\",\"c\")",
		"\x07bell\x1b[31m":                      "bell [31m",
	}
	for in, want := range cases {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}
