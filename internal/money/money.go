// internal/money/money.go
// Package money holds the integer-kobo money type and the strict Nigerian amount parser.
// There is no floating point anywhere in this package.
package money

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	CurrencyNGN = "NGN"

	// MaxKobo is the largest single amount accepted: 100 billion naira. It keeps sums of
	// hundreds of thousands of rows far from int64 overflow.
	MaxKobo Kobo = 10_000_000_000_000

	maxWholeDigits = 12 // MaxKobo is 12 naira digits

	nairaSign      = "₦"
	unicodeMinus   = "−"
	zeroWidthSpace = rune(0x200b)
	byteOrderMark  = rune(0xfeff)
)

// Kobo is a signed amount in kobo (1/100 naira). Positive is money in, negative is money out.
type Kobo int64

// Money is the API shape for an amount: integer minor units plus the currency code.
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func NGN(k Kobo) Money { return Money{Amount: int64(k), Currency: CurrencyNGN} }

const (
	CodeEmpty    = "empty"
	CodeInvalid  = "invalid_format"
	CodeSign     = "conflicting_signs"
	CodeGrouping = "bad_grouping"
	CodeDecimals = "too_many_decimals"
	CodeExponent = "exponent_not_allowed"
	CodeRange    = "out_of_range"
)

// ParseError carries a stable machine code and never echoes the input.
type ParseError struct{ Code string }

func (e *ParseError) Error() string { return "invalid amount: " + e.Code }

func fail(code string) (Kobo, error) { return 0, &ParseError{Code: code} }

// ParseNGN reads one Nigerian-format amount: optional sign or parentheses, optional naira marker
// (the naira sign, NGN, or N), thousands separators only in strict groups of three, and at most
// two decimals. Exponents, other currencies, other digit scripts and anything ambiguous are errors.
// Negative zero parses to 0; callers decide whether zero is acceptable.
func ParseNGN(raw string) (Kobo, error) {
	s := strings.TrimFunc(raw, isBlank)
	if s == "" {
		return fail(CodeEmpty)
	}
	negative, signed := false, false
	if len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		negative, signed = true, true
		s = strings.TrimFunc(s[1:len(s)-1], isBlank)
	}
	// A sign may come before or after the naira marker, but only once overall.
	for pass := 0; pass < 2; pass++ {
		if rest, minus, ok := cutSign(s); ok {
			if signed {
				return fail(CodeSign)
			}
			negative, signed = minus, true
			s = strings.TrimFunc(rest, isBlank)
		}
		if pass == 0 {
			s = strings.TrimFunc(cutCurrency(s), isBlank)
		}
	}
	if strings.ContainsAny(s, "eE") {
		return fail(CodeExponent)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if hasDot && (frac == "" || !allDigits(frac)) {
		return fail(CodeInvalid)
	}
	if len(frac) > 2 {
		return fail(CodeDecimals)
	}
	digits, code := wholeDigits(whole, hasDot)
	if code != "" {
		return fail(code)
	}
	trimmed := strings.TrimLeft(digits, "0")
	if len(trimmed) > maxWholeDigits {
		return fail(CodeRange)
	}
	var naira uint64
	for i := 0; i < len(trimmed); i++ {
		naira = naira*10 + uint64(trimmed[i]-'0')
	}
	var cents uint64
	switch len(frac) {
	case 1:
		cents = uint64(frac[0]-'0') * 10
	case 2:
		cents = uint64(frac[0]-'0')*10 + uint64(frac[1]-'0')
	}
	total := naira*100 + cents
	if total > uint64(MaxKobo) {
		return fail(CodeRange)
	}
	k := Kobo(total)
	if negative {
		k = -k
	}
	return k, nil
}

// wholeDigits validates the integer part and returns it without separators.
func wholeDigits(whole string, hasDot bool) (string, string) {
	if whole == "" {
		if hasDot {
			return "0", ""
		}
		return "", CodeInvalid
	}
	if !strings.Contains(whole, ",") {
		if !allDigits(whole) {
			return "", CodeInvalid
		}
		return whole, ""
	}
	groups := strings.Split(whole, ",")
	for i, g := range groups {
		if g == "" {
			return "", CodeGrouping
		}
		if !allDigits(g) {
			return "", CodeInvalid
		}
		if (i == 0 && len(g) > 3) || (i > 0 && len(g) != 3) {
			return "", CodeGrouping
		}
	}
	return strings.Join(groups, ""), ""
}

func cutSign(s string) (rest string, minus, ok bool) {
	switch {
	case strings.HasPrefix(s, "-"):
		return s[1:], true, true
	case strings.HasPrefix(s, "+"):
		return s[1:], false, true
	case strings.HasPrefix(s, unicodeMinus):
		return s[len(unicodeMinus):], true, true
	}
	return s, false, false
}

func cutCurrency(s string) string {
	switch {
	case strings.HasPrefix(s, nairaSign):
		return s[len(nairaSign):]
	case len(s) > 3 && strings.EqualFold(s[:3], "NGN"):
		return s[3:]
	case len(s) > 1 && (s[0] == 'N' || s[0] == 'n'):
		rest := strings.TrimFunc(s[1:], isBlank)
		if rest != "" && (rest[0] == '.' || (rest[0] >= '0' && rest[0] <= '9')) {
			return rest
		}
	}
	return s
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isBlank(r rune) bool { return unicode.IsSpace(r) || r == zeroWidthSpace || r == byteOrderMark }

// Format renders the amount as naira with thousands separators, for example 1,250,000.50.
func (k Kobo) Format() string {
	magnitude := uint64(k)
	sign := ""
	if k < 0 {
		magnitude = uint64(-k)
		sign = "-"
	}
	whole := strconv.FormatUint(magnitude/100, 10)
	var grouped strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(c)
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), magnitude%100)
}
