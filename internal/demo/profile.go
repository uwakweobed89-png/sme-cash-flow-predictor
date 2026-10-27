// internal/demo/profile.go
// Package demo builds the one-call demo business: a deterministic six month ledger for a small Lagos
// shop, so a new user can see the forecast, the charts and a low-balance alert without importing data.
package demo

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

const (
	// Seed fixes the generator, so the same clock always produces the same ledger.
	Seed uint64 = 20_261_027
	// HistoryDays is how many days of history the demo holds, ending the day before the clock's UTC date.
	HistoryDays = 180

	// BusinessName and AccountName are what the owner sees.
	BusinessName = "Demo shop"
	AccountName  = "Demo bank account"
	AccountKind  = "bank"

	// OpeningBalanceKobo and OperatingReserveKobo were tuned once, with the fixed test clock in
	// service_test.go, so the seeded business ends with exactly one open low_balance alert. Changing
	// the amounts below means retuning these two.
	OpeningBalanceKobo   int64 = 120_000_000   // NGN 1,200,000
	OperatingReserveKobo int64 = 1_150_000_000 // NGN 11,500,000

	payrollDayOfMonth = 28
	rentDayOfMonth    = 1
	koboPerNaira      = 100

	payrollNaira = 450_000
	rentNaira    = 300_000

	// Per day ranges; both ends are inclusive and in naira.
	minSalesPerDay    = 2
	maxSalesPerDay    = 4
	minSaleNaira      = 25_000
	maxSaleNaira      = 90_000
	minExpensesPerDay = 1
	maxExpensesPerDay = 3
	minExpenseNaira   = 20_000
	maxExpenseNaira   = 80_000

	// Roughly one expense in this many is an electricity or airtime bill instead of a supplier or transfer.
	utilityOneIn = 6
)

// salesNarrations are credits; expenseNarrations are debits. Each phrase is matched by the ledger
// categorizer, so the demo shows POS settlements, transfers in, suppliers, electricity, airtime and
// transfers out. The payroll and rent narrations are used on their fixed days.
var (
	salesNarrations = []string{
		"POS SETTLEMENT NIBSS",
		"POS SETTLEMENT PAYSTACK",
		"TRANSFER FROM CUSTOMER",
		"NIP TRANSFER CUSTOMER PAYMENT",
	}
	supplierNarrations = []string{
		"SUPPLIER PAYMENT STOCK",
		"PURCHASE OF GOODS FROM SUPPLIER",
	}
	utilityNarrations = []string{
		"IKEDC ELECTRICITY TOKEN",
		"MTN AIRTIME TOPUP",
	}
	transferOutNarrations = []string{
		"TRANSFER TO DRIVER",
		"NIP TRANSFER TO VENDOR",
	}
	payrollNarration = "STAFF SALARIES"
	rentNarration    = "SHOP RENT"
)

// Rows returns days of provider rows ending the day before end's UTC date (so a fixed end gives the same
// rows every time). It is pure: the only inputs are seed, end and days, and it never reads the clock.
func Rows(seed uint64, end time.Time, days int) []ledger.ProviderRow {
	endDay := end.UTC().Truncate(24 * time.Hour)
	rng := rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15))
	var rows []ledger.ProviderRow
	for offset := days; offset >= 1; offset-- {
		day := endDay.AddDate(0, 0, -offset)
		n := 0
		add := func(naira int64, narration string) {
			n++
			rows = append(rows, ledger.ProviderRow{
				ExternalID: fmt.Sprintf("demo-%s-%d", day.Format("20060102"), n),
				PostedOn:   day,
				AmountKobo: naira * koboPerNaira,
				Narration:  narration,
			})
		}
		for i := minSalesPerDay + rng.IntN(maxSalesPerDay-minSalesPerDay+1); i > 0; i-- {
			add(drawNaira(rng, minSaleNaira, maxSaleNaira), pick(rng, salesNarrations))
		}
		for i := minExpensesPerDay + rng.IntN(maxExpensesPerDay-minExpensesPerDay+1); i > 0; i-- {
			amount := -drawNaira(rng, minExpenseNaira, maxExpenseNaira)
			switch {
			case rng.IntN(utilityOneIn) == 0:
				add(amount, pick(rng, utilityNarrations))
			case rng.IntN(2) == 0:
				add(amount, pick(rng, supplierNarrations))
			default:
				add(amount, pick(rng, transferOutNarrations))
			}
		}
		if day.Day() == payrollDayOfMonth {
			add(-payrollNaira, payrollNarration)
		}
		if day.Day() == rentDayOfMonth {
			add(-rentNaira, rentNarration)
		}
	}
	return rows
}

func drawNaira(rng *rand.Rand, lowest, highest int64) int64 {
	return lowest + rng.Int64N(highest-lowest+1)
}

func pick(rng *rand.Rand, options []string) string { return options[rng.IntN(len(options))] }
