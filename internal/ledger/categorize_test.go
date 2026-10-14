// internal/ledger/categorize_test.go
package ledger

import (
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

func TestCategorize(t *testing.T) {
	in, out := money.Kobo(100000), money.Kobo(-100000)
	cases := []struct {
		narration string
		amount    money.Kobo
		want      Category
	}{
		{"POS SETTLEMENT 0501 TERMINAL 2044", in, CategoryPOSSettlement},
		{"pos settlement", in, CategoryPOSSettlement},
		{"NIP TRANSFER TO ADE STAFF SALARY JAN", out, CategoryPayroll},
		{"PAYROLL JAN 2026", out, CategoryPayroll},
		{"NIP TRANSFER TO LANDLORD RENT MARCH", out, CategoryRent},
		{"NEPA PREPAID TOKEN 4521-8890", out, CategoryElectricity},
		{"IKEJA ELECTRIC PAYMENT", out, CategoryElectricity},
		{"MTN AIRTIME 08031234567", out, CategoryAirtimeData},
		{"AIRTEL DATA BUNDLE", out, CategoryAirtimeData},
		{"PAYMENT TO SUPPLIER BOLA VENTURES", out, CategorySupplier},
		{"NIP TRANSFER FROM CHIDI OKAFOR", in, CategoryTransferIn},
		{"TRF TO EMEKA", out, CategoryTransferOut},
		{"", in, CategoryUncategorized},
		{"UNKNOWN THING", out, CategoryUncategorized},
	}
	for _, tc := range cases {
		got, rule := Categorize(tc.narration, tc.amount)
		if got != tc.want {
			t.Errorf("Categorize(%q, %d) = %s (%s), want %s", tc.narration, tc.amount, got, rule, tc.want)
		}
		if rule == "" {
			t.Errorf("rule id must never be empty for %q", tc.narration)
		}
	}
}

func TestCategorizeMatchesWholeWordsOnly(t *testing.T) {
	for _, narration := range []string{"CURRENT ACCOUNT MAINTENANCE", "RENTAL INCOME", "DATABASE HOSTING", "TRANSFERRED BALANCE", "POSITIVE ADJUSTMENT", "GLOBAL VENTURES"} {
		for _, amount := range []money.Kobo{-5000, 5000} {
			if got, rule := Categorize(narration, amount); got != CategoryUncategorized {
				t.Errorf("Categorize(%q, %d) = %s via %s; substrings must not match", narration, amount, got, rule)
			}
		}
	}
}

func TestCategorizeRespectsDirection(t *testing.T) {
	if got, _ := Categorize("POS SETTLEMENT", -5000); got == CategoryPOSSettlement {
		t.Error("a POS settlement is money in; an outflow with that text is not a settlement")
	}
	if got, _ := Categorize("SALARY", 5000); got == CategoryPayroll {
		t.Error("payroll is money out")
	}
}

func TestCategorizeIsDeterministicAndVersioned(t *testing.T) {
	a, ra := Categorize("NIP TRANSFER TO LANDLORD RENT", -100)
	b, rb := Categorize("NIP TRANSFER TO LANDLORD RENT", -100)
	if a != b || ra != rb {
		t.Fatal("categorization must be deterministic")
	}
	if CategorizerVersion != 1 {
		t.Fatalf("version is %d; bump it (and add a test for the new rules) whenever a rule changes", CategorizerVersion)
	}
}
