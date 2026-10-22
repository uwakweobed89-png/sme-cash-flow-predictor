// internal/ingest/csv/normalize.go
package csvingest

import (
	"strings"
	"unicode"
)

// cleanText turns control characters, line and paragraph separators, zero-width characters and
// bidirectional formatting characters into spaces, collapses runs of whitespace and trims. It keeps
// everything else verbatim (including a leading "=" or "@"): see the formula-injection decision.
// CleanText strips control and invisible characters and collapses whitespace, exactly as the parser
// does to a narration, so other sources store text the same way.
func CleanText(s string) string { return cleanText(s) }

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
		r == 0x2028 || r == 0x2029 || r == 0xFEFF ||
		(r >= 0x200B && r <= 0x200F) ||
		(r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069)
}
