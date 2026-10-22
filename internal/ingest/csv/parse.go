// internal/ingest/csv/parse.go
// Package csvingest turns a bank-statement CSV into validated rows or row-level errors.
// It never touches the database and never guesses: anything ambiguous is an error.
package csvingest

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	MaxFileBytes      = 5 << 20
	maxNarrationRunes = 500
	maxValueRunes     = 40
	earliestYear      = 2000
)

type Limits struct {
	MaxBytes       int
	MaxRows        int
	MaxRecordBytes int
	MaxColumns     int
	MaxErrors      int
}

func DefaultLimits() Limits {
	return Limits{MaxBytes: MaxFileBytes, MaxRows: 10_000, MaxRecordBytes: 8 << 10, MaxColumns: 50, MaxErrors: 100}
}

// RowError describes one problem. Line is 1-based in the uploaded file; 0 means the whole file.
// Message is fixed text per code; Value is a short, cleaned excerpt of the offending cell.
type RowError struct {
	Line    int    `json:"line"`
	Column  string `json:"column,omitempty"`
	Code    string `json:"code"`
	Detail  string `json:"detail,omitempty"`
	Message string `json:"message"`
	Value   string `json:"value,omitempty"`
}

type Result struct {
	Rows           []Row
	Errors         []RowError
	Truncated      bool // parsing stopped early because MaxErrors was reached
	NumericDates   bool // at least one d/m/y date was read
	DayFirstProven bool // at least one d/m/y date had a first number above 12
}

// OK is true only when the file produced at least one row and no errors.
func (r Result) OK() bool { return len(r.Errors) == 0 && len(r.Rows) > 0 }

var messages = map[string]string{
	"empty_file":                 "The file is empty.",
	"too_large":                  "The file is larger than 5 MiB.",
	"unsupported_encoding":       "The file is UTF-16. Save it as CSV UTF-8 and try again.",
	"binary_file":                "The file is not a text CSV.",
	"not_utf8":                   "The file is not UTF-8. Save it as CSV UTF-8 and try again.",
	"wrong_delimiter":            "Columns must be separated by commas.",
	"malformed_csv":              "The file has a quoting error near this line.",
	"missing_header":             "A required column is missing from the header row.",
	"duplicate_header":           "The same column name appears twice in the header row.",
	"ambiguous_amount_columns":   "Use either one Amount column or Debit and Credit columns, not both.",
	"too_many_columns":           "The file has more than 50 columns.",
	"too_many_rows":              "The file has more than 10,000 rows. Split it and import each part.",
	"no_data_rows":               "The file has a header but no transactions.",
	"column_count":               "This row has a different number of columns than the header.",
	"row_too_long":               "This row is longer than 8 KiB.",
	"invalid_date":               "The date is not a real date in DD/MM/YYYY, YYYY-MM-DD or DD Mon YYYY form.",
	"date_month_first":           "This date looks like MM/DD/YYYY. Export dates as DD/MM/YYYY.",
	"date_out_of_range":          "The date is before 2000 or in the future.",
	"invalid_amount":             "The amount is not a valid naira amount.",
	"zero_amount":                "The amount is zero.",
	"both_debit_and_credit":      "Both Debit and Credit have an amount on this row.",
	"negative_in_split_column":   "Debit and Credit amounts must not be negative.",
	"narration_too_long":         "The narration is longer than 500 characters.",
	"ambiguous_direction_column": "The file has one Amount column and a column that marks debits and credits. Export separate Debit and Credit columns, or a signed Amount.",
	"balance_row":                "This looks like an opening, closing or total balance row, not a transaction. Remove it and upload again.",
}

func fileError(line int, code, detail string) RowError {
	return RowError{Line: line, Code: code, Detail: detail, Message: messages[code]}
}

// directionValues are the cell values of a column that marks each row as money in or out.
// Cells are compared after directionKey, so "Dr.", "D R" and full-width "ＤＲ" all read as "dr".
var directionValues = map[string]bool{
	"d": true, "c": true, "dr": true, "cr": true, "debit": true, "credit": true,
	"withdrawal": true, "withdrawals": true, "deposit": true, "deposits": true,
	"outflow": true, "inflow": true, "lodgement": true, "lodgements": true,
}

type parser struct {
	dirCandidate []bool // per column: not read by the parser
	dirSeen      []bool // per column: at least one cell is a direction value
	lim          Limits
	today        time.Time
	res          Result
	total        int
}

// Parse validates and reads a whole statement. data must already be size-capped by the caller
// (the HTTP layer enforces 5 MiB); Parse re-checks defensively.
func Parse(data []byte, today time.Time, lim Limits) Result {
	p := &parser{lim: lim, today: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)}
	p.run(data)
	if len(p.res.Errors) > 0 {
		p.res.Rows = nil
	}
	return p.res
}

// add records an error and reports whether parsing may continue.
func (p *parser) add(e RowError) bool {
	if len(p.res.Errors) >= p.lim.MaxErrors {
		p.res.Truncated = true // an error was refused, so the list is incomplete
		return false
	}
	p.res.Errors = append(p.res.Errors, e)
	return true
}

func (p *parser) run(data []byte) {
	switch {
	case len(data) > p.lim.MaxBytes:
		p.add(fileError(0, "too_large", ""))
		return
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		p.add(fileError(0, "unsupported_encoding", ""))
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	switch {
	case bytes.IndexByte(data, 0) >= 0:
		p.add(fileError(0, "binary_file", ""))
		return
	case !utf8.Valid(data):
		p.add(fileError(0, "not_utf8", ""))
		return
	case len(bytes.TrimSpace(data)) == 0:
		p.add(fileError(0, "empty_file", ""))
		return
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	header, line, size, err := p.next(r)
	if err != nil {
		p.readError(err)
		return
	}
	switch {
	case size > int64(p.lim.MaxRecordBytes):
		p.add(fileError(line, "row_too_long", ""))
		return
	case len(header) == 1 && strings.ContainsAny(header[0], ";\t|"):
		p.add(fileError(line, "wrong_delimiter", ""))
		return
	case len(header) > p.lim.MaxColumns:
		p.add(fileError(line, "too_many_columns", ""))
		return
	}
	cols, errs := resolveColumns(header)
	if len(errs) > 0 {
		for _, e := range errs {
			if !p.add(e) {
				return
			}
		}
		return
	}

	p.dirCandidate, p.dirSeen = make([]bool, len(header)), make([]bool, len(header))
	for i := range header {
		p.dirCandidate[i] = !cols.mapped(i)
	}
	for {
		rec, line, size, err := p.next(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			p.readError(err)
			return
		}
		if blank(rec) {
			continue
		}
		p.total++
		if p.total > p.lim.MaxRows {
			p.add(fileError(0, "too_many_rows", ""))
			return
		}
		if size > int64(p.lim.MaxRecordBytes) {
			if !p.add(fileError(line, "row_too_long", "")) {
				return
			}
			continue
		}
		if len(rec) != len(header) {
			if !p.add(fileError(line, "column_count", "")) {
				return
			}
			continue
		}
		p.trackDirection(rec)
		p.parseRow(rec, line, cols)
		if p.res.Truncated {
			return
		}
	}
	if cols.amount >= 0 && p.hasDirectionColumn() {
		p.add(fileError(1, "ambiguous_direction_column", ""))
		return
	}
	if p.total == 0 {
		p.add(fileError(0, "no_data_rows", ""))
		return
	}
	if len(p.res.Errors) == 0 {
		assignKeys(p.res.Rows)
	}
}

// next reads one record and returns its first line and how many input bytes it spanned.
func (p *parser) next(r *csv.Reader) (rec []string, line int, size int64, err error) {
	before := r.InputOffset()
	rec, err = r.Read()
	if err != nil {
		return nil, 0, 0, err
	}
	line, _ = r.FieldPos(0)
	return rec, line, r.InputOffset() - before, nil
}

func (p *parser) readError(err error) {
	line := 0
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		line = pe.StartLine
	}
	p.add(fileError(line, "malformed_csv", ""))
}

// carryTokens are the carry-forward markers a statement prints in place of a narration.
const carryTokens = `b f|c f|b d|c d|bf|cf|bd|cd|b fwd|c fwd|bfwd|cfwd|forward|brought (?:forward|fwd|down)|carried (?:forward|fwd|down)`

// A tail of digits and spaces is a figure printed in the narration ("Balance C/F 1,200.00" normalises to
// "balance c f 1 200 00"). Free text after "opening balance" stays allowed: "Opening balance for new shop
// stock" is a real purchase, and a rejection there would block a valid file.
var balanceRowPattern = regexp.MustCompile(`^(?:` +
	`(?:opening|closing) bal(?:ance)?(?: [0-9 ]*| (?:as )?(?:at|on|of) .*| (?:` + carryTokens + `|total)(?: [0-9 ]*)?)?|` +
	`(?:bal(?:ance)? )?(?:` + carryTokens + `)(?: [0-9 ]*)?|` +
	`(?:(?:grand |sub ?)?totals?)(?: (?:debits?|credits?|debit credit|credit debit|withdrawals?|deposits?|lodgements?|amount))?` +
	`)$`)

// balanceRow reports narrations that label an opening, closing or total line. Some statements carry
// these with a single filled amount cell, which would otherwise import as a real transaction.
func balanceRow(narration string) bool {
	return balanceRowPattern.MatchString(normHeader(narration))
}

// trackDirection notes, for every column the parser does not read, whether any cell is a debit or credit
// marker. One marker is enough: a column that also holds "REV" or "Charge" is still a direction column, and
// a single Amount column next to it would import every outflow as income.
func (p *parser) trackDirection(rec []string) {
	for i, cell := range rec {
		if p.dirCandidate[i] && directionValues[directionKey(cell)] {
			p.dirSeen[i] = true
		}
	}
}

// directionKey lower-cases a cell, folds full-width letters to ASCII and keeps only letters, so spacing,
// dots and non-breaking spaces cannot hide a marker.
func directionKey(cell string) string {
	var b strings.Builder
	for _, r := range cell {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		if unicode.IsLetter(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func (p *parser) hasDirectionColumn() bool {
	for i := range p.dirCandidate {
		if p.dirCandidate[i] && p.dirSeen[i] {
			return true
		}
	}
	return false
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func (p *parser) parseRow(rec []string, line int, c columns) {
	row := Row{Line: line}
	ok := true
	reject := func(column, code, detail, value string) {
		ok = false
		p.add(RowError{Line: line, Column: column, Code: code, Detail: detail, Message: messages[code], Value: excerpt(value)})
	}

	date, code := parseDate(rec[c.date])
	switch {
	case code != "":
		reject("date", code, "", rec[c.date])
	case date.day.Year() < earliestYear || date.day.After(p.today.AddDate(0, 0, 1)):
		reject("date", "date_out_of_range", "", rec[c.date])
	default:
		row.PostedOn = date.day
		p.res.NumericDates = p.res.NumericDates || date.numeric
		p.res.DayFirstProven = p.res.DayFirstProven || date.dayFirstProof
	}

	row.Narration = cleanText(rec[c.narration])
	if utf8.RuneCountInString(row.Narration) > maxNarrationRunes {
		reject("narration", "narration_too_long", "", row.Narration)
	}
	if balanceRow(row.Narration) {
		reject("narration", "balance_row", "", row.Narration)
	}
	if c.reference >= 0 {
		row.Reference = cleanText(rec[c.reference])
	}

	amount, column, code, detail := readAmount(rec, c)
	if code != "" {
		reject(column, code, detail, rec[valueIndex(c, column)])
	} else {
		row.Amount = amount
	}

	if ok {
		p.res.Rows = append(p.res.Rows, row)
	}
}

// readAmount returns the signed amount of a row, or the column, code and detail of the problem.
func readAmount(rec []string, c columns) (money.Kobo, string, string, string) {
	if c.amount >= 0 {
		k, err := money.ParseNGN(rec[c.amount])
		if err != nil {
			return 0, "amount", "invalid_amount", detailOf(err)
		}
		if k == 0 {
			return 0, "amount", "zero_amount", ""
		}
		return k, "", "", ""
	}
	debit, err := optionalAmount(rec[c.debit])
	if err != nil {
		return 0, "debit", "invalid_amount", detailOf(err)
	}
	credit, err := optionalAmount(rec[c.credit])
	if err != nil {
		return 0, "credit", "invalid_amount", detailOf(err)
	}
	switch {
	case debit < 0:
		return 0, "debit", "negative_in_split_column", ""
	case credit < 0:
		return 0, "credit", "negative_in_split_column", ""
	case debit != 0 && credit != 0:
		return 0, "debit", "both_debit_and_credit", ""
	case debit == 0 && credit == 0:
		return 0, "debit", "zero_amount", ""
	}
	return credit - debit, "", "", ""
}

// optionalAmount treats an empty cell or a lone dash as zero, which is how banks mark the unused
// side of a debit/credit pair. Everything else must be a valid amount.
func optionalAmount(s string) (money.Kobo, error) {
	if t := strings.TrimSpace(s); t == "" || t == "-" {
		return 0, nil
	}
	return money.ParseNGN(s)
}

func detailOf(err error) string {
	var pe *money.ParseError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func valueIndex(c columns, column string) int {
	switch column {
	case "debit":
		return c.debit
	case "credit":
		return c.credit
	}
	return c.amount
}

func excerpt(s string) string {
	s = cleanText(s)
	runes := []rune(s)
	if len(runes) > maxValueRunes {
		runes = runes[:maxValueRunes]
	}
	return string(runes)
}
