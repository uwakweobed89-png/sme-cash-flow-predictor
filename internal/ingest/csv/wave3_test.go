package csvingest

import "testing"

func TestBalanceNarrationsWithTrailingTextAreRejected(t *testing.T) {
	for _, narration := range []string{
		"OPENING BALANCE B/F", "Closing Balance: 1,000.00", "Balance C/F 1,200.00", "Closing Balance - Total",
		"Balance b/d", "B/D", "C/D", "Brought down", "Balance carried down",
	} {
		res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026,\"" + narration + "\",,\"5,000.00\"\n"))
		if res.OK() || res.Errors[0].Code != "balance_row" {
			t.Errorf("%q: want balance_row, got ok=%v %+v", narration, res.OK(), res.Errors)
		}
	}
	for _, narration := range []string{"TOTAL ENERGIES FUEL", "Balance transfer fee", "Bdc exchange", "Closing down sale refund"} {
		if res := parse([]byte("Date,Narration,Debit,Credit\n01/01/2026,\"" + narration + "\",,\"5,000.00\"\n")); !res.OK() {
			t.Errorf("%q is an ordinary narration: %+v", narration, res.Errors)
		}
	}
}

func TestOneStrayValueDoesNotHideADirectionColumn(t *testing.T) {
	cases := map[string]string{
		"reversal row":      "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",DR\n07/01/2026,FIX,\"100.00\",REV\n",
		"withdrawal":        "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",Withdrawal\n",
		"deposit":           "Date,Narration,Amount,Type\n06/01/2026,SALE,\"5,000.00\",Deposit\n",
		"outflow":           "Date,Narration,Amount,Flow\n06/01/2026,RENT,\"5,000.00\",Outflow\n",
		"inflow":            "Date,Narration,Amount,Flow\n06/01/2026,SALE,\"5,000.00\",Inflow\n",
		"dotted":            "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",Dr.\n",
		"spaced":            "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",D R\n",
		"non-breaking":      "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",D R\n",
		"full width":        "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",ＤＲ\n",
		"debit then charge": "Date,Narration,Amount,Type\n06/01/2026,RENT,\"5,000.00\",Debit\n07/01/2026,FEE,\"50.00\",Charge\n",
	}
	for name, data := range cases {
		res := parse([]byte(data))
		if res.OK() || res.Errors[0].Code != "ambiguous_direction_column" {
			t.Errorf("%s: want ambiguous_direction_column, got ok=%v %+v", name, res.OK(), res.Errors)
		}
	}
}
