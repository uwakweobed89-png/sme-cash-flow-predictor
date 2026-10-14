// internal/ingest/csv/header.go
package csvingest

import (
	"regexp"
	"strings"
)

// Aliases are ordered by priority: when a file has several columns for one meaning (for example
// "Trans Date" and "Value Date"), the earliest alias in the list wins and the others are ignored.
// Unknown columns (balance, branch, channel) are ignored. These names are guesses at Nigerian bank
// exports and must be checked against real samples (Owner Decision 6).
var aliasOrder = map[string][]string{
	"date":      {"transaction date", "trans date", "txn date", "posted date", "posting date", "date", "value date"},
	"narration": {"narration", "description", "transaction details", "transaction description", "details", "remarks", "particulars"},
	"reference": {"reference", "transaction reference", "reference number", "ref no", "ref", "txn ref", "trans ref"},
	"amount":    {"amount", "transaction amount"},
	"debit":     {"debit", "debits", "debit amount", "withdrawal", "withdrawals", "money out", "paid out", "dr"},
	"credit":    {"credit", "credits", "credit amount", "deposit", "deposits", "money in", "paid in", "cr"},
}

type alias struct {
	canonical string
	priority  int
}

var aliasIndex = func() map[string]alias {
	m := map[string]alias{}
	for canonical, names := range aliasOrder {
		for priority, name := range names {
			m[name] = alias{canonical: canonical, priority: priority}
		}
	}
	return m
}()

// directionHeaders name a column that says whether an amount is money in or out. With a single Amount
// column such a column changes the meaning of every row, and the parser does not read it, so the file
// is rejected instead of importing debits as income.
var directionHeaders = map[string]bool{
	"dr cr": true, "cr dr": true, "d c": true, "c d": true, "drcr": true, "crdr": true, "dc": true,
	"debit credit": true, "credit debit": true, "debit or credit": true, "indicator": true,
	"dc indicator": true, "dr cr indicator": true, "dr cr flag": true, "d c flag": true,
	"debit credit indicator": true, "cr dr indicator": true, "direction": true, "sign": true,
}

var headerNoise = regexp.MustCompile(`\([^)]*\)|[^a-z0-9 ]+`)

// normHeader lower-cases, drops parenthesised units such as "(NGN)", punctuation and the naira sign,
// and collapses spaces: "Debit (NGN)" and "Ref. No" become "debit" and "ref no".
func normHeader(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "₦", ""))
	s = headerNoise.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

type columns struct{ date, narration, reference, amount, debit, credit int }

// mapped reports whether the parser reads column index i.
func (c columns) mapped(i int) bool {
	return i == c.date || i == c.narration || i == c.reference || i == c.amount || i == c.debit || i == c.credit
}

func (c *columns) set(canonical string, index int) {
	switch canonical {
	case "date":
		c.date = index
	case "narration":
		c.narration = index
	case "reference":
		c.reference = index
	case "amount":
		c.amount = index
	case "debit":
		c.debit = index
	case "credit":
		c.credit = index
	}
}

// resolveColumns maps the header to column indexes or returns file-level errors on line 1.
func resolveColumns(header []string) (columns, []RowError) {
	cols := columns{-1, -1, -1, -1, -1, -1}
	seen := map[string]bool{}
	chosen := map[string]int{}
	var errs []RowError
	sawDirection := false
	for i, cell := range header {
		name := normHeader(cell)
		if directionHeaders[name] {
			sawDirection = true
		}
		a, known := aliasIndex[name]
		if !known {
			continue
		}
		if seen[name] {
			errs = append(errs, fileError(1, "duplicate_header", a.canonical))
			continue
		}
		seen[name] = true
		if best, ok := chosen[a.canonical]; ok && best <= a.priority {
			continue
		}
		chosen[a.canonical] = a.priority
		cols.set(a.canonical, i)
	}
	if len(errs) > 0 {
		return cols, errs
	}
	var missing []string
	if cols.date < 0 {
		missing = append(missing, "date")
	}
	if cols.narration < 0 {
		missing = append(missing, "narration")
	}
	if cols.amount >= 0 && sawDirection {
		return cols, []RowError{fileError(1, "ambiguous_direction_column", "")}
	}
	hasSplit := cols.debit >= 0 && cols.credit >= 0
	switch {
	case cols.amount >= 0 && (cols.debit >= 0 || cols.credit >= 0):
		return cols, []RowError{fileError(1, "ambiguous_amount_columns", "")}
	case cols.amount < 0 && !hasSplit:
		missing = append(missing, "amount, or both debit and credit")
	}
	if len(missing) > 0 {
		return cols, []RowError{fileError(1, "missing_header", strings.Join(missing, "; "))}
	}
	return cols, nil
}
