// internal/ledger/categorize.go
package ledger

import (
	"strings"
	"unicode"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// CategorizerVersion must be bumped whenever any rule changes. It is stored on every transaction.
const CategorizerVersion = 1

type Category string

const (
	CategoryPOSSettlement Category = "pos_settlement"
	CategoryPayroll       Category = "payroll"
	CategoryRent          Category = "rent"
	CategoryElectricity   Category = "electricity"
	CategoryAirtimeData   Category = "airtime_data"
	CategorySupplier      Category = "supplier"
	CategoryTransferIn    Category = "transfer_in"
	CategoryTransferOut   Category = "transfer_out"
	CategoryUncategorized Category = "uncategorized"
)

const ruleNone = "none"

type direction int

const (
	anyDirection direction = iota
	inflow
	outflow
)

type rule struct {
	id       string
	category Category
	dir      direction
	phrases  [][]string // each phrase is a sequence of whole words
}

// Rules run in order and the first match wins, so specific purposes (rent, payroll) are listed
// before the generic transfer rules. Keywords are guesses at Nigerian narrations (Owner Decision 6).
var rules = []rule{
	{"electricity-1", CategoryElectricity, outflow, words("NEPA", "PHCN", "ELECTRICITY", "IKEDC", "EKEDC", "EEDC", "AEDC", "KEDCO", "BEDC", "IKEJA ELECTRIC", "EKO ELECTRIC")},
	{"airtime-1", CategoryAirtimeData, outflow, words("AIRTIME", "VTU", "DATA", "MTN", "GLO", "AIRTEL", "9MOBILE")},
	{"payroll-1", CategoryPayroll, outflow, words("SALARY", "SALARIES", "PAYROLL", "WAGES")},
	{"rent-1", CategoryRent, outflow, words("RENT", "LANDLORD")},
	{"pos-1", CategoryPOSSettlement, inflow, words("POS SETTLEMENT", "POS SETT", "POS CREDIT", "NIBSS POS", "PAYSTACK", "FLUTTERWAVE", "MONNIFY")},
	{"supplier-1", CategorySupplier, outflow, words("SUPPLIER", "SUPPLIERS", "SUPPLIES", "PURCHASE", "PROCUREMENT")},
	{"transfer-in-1", CategoryTransferIn, inflow, words("TRANSFER", "TRF", "NIP", "NEFT", "USSD")},
	{"transfer-out-1", CategoryTransferOut, outflow, words("TRANSFER", "TRF", "NIP", "NEFT", "USSD")},
}

func words(phrases ...string) [][]string {
	out := make([][]string, len(phrases))
	for i, p := range phrases {
		out[i] = strings.Fields(p)
	}
	return out
}

// Categorize returns the category and the id of the rule that matched. Matching is on whole words
// (so RENT does not match CURRENT or RENTAL) and respects the sign of the amount.
func Categorize(narration string, amount money.Kobo) (Category, string) {
	tokens := tokenize(narration)
	for _, r := range rules {
		if r.dir == inflow && amount <= 0 || r.dir == outflow && amount >= 0 {
			continue
		}
		for _, phrase := range r.phrases {
			if hasPhrase(tokens, phrase) {
				return r.category, r.id
			}
		}
	}
	return CategoryUncategorized, ruleNone
}

func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func hasPhrase(tokens, phrase []string) bool {
	if len(phrase) == 0 || len(tokens) < len(phrase) {
		return false
	}
	for i := 0; i+len(phrase) <= len(tokens); i++ {
		match := true
		for j, w := range phrase {
			if tokens[i+j] != w {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
