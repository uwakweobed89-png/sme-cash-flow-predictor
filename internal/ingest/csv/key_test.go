// internal/ingest/csv/key_test.go
package csvingest

import (
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestAssignKeysKeepsGenuineRepeats(t *testing.T) {
	rows := []Row{
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
		{PostedOn: day("2026-01-05"), Amount: -50000, Narration: "POS WITHDRAWAL"},
	}
	assignKeys(rows)
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ExternalID] {
			t.Fatalf("two identical rows got the same key %s", r.ExternalID)
		}
		seen[r.ExternalID] = true
	}
	again := []Row{rows[0], rows[1], rows[2]}
	for i := range again {
		again[i].ExternalID = ""
	}
	assignKeys(again)
	for i := range rows {
		if rows[i].ExternalID != again[i].ExternalID {
			t.Fatalf("keys are not deterministic at row %d", i)
		}
	}
}

func TestAssignKeysIgnoresFormatting(t *testing.T) {
	a := []Row{{PostedOn: day("2026-01-05"), Amount: 125000050, Narration: "Pos  Settlement\n0501", Reference: " REF-9 "}}
	b := []Row{{PostedOn: day("2026-01-05"), Amount: 125000050, Narration: "POS SETTLEMENT 0501", Reference: "ref-9"}}
	a[0].Narration, a[0].Reference = cleanText(a[0].Narration), cleanText(a[0].Reference)
	b[0].Narration, b[0].Reference = cleanText(b[0].Narration), cleanText(b[0].Reference)
	assignKeys(a)
	assignKeys(b)
	if a[0].ExternalID != b[0].ExternalID {
		t.Fatalf("case and whitespace must not change the key: %s vs %s", a[0].ExternalID, b[0].ExternalID)
	}
}

func TestAssignKeysDistinguishesDateAmountSignNarrationReference(t *testing.T) {
	base := Row{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "A", Reference: "R"}
	variants := []Row{
		base,
		{PostedOn: day("2026-01-06"), Amount: 5000, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: -5000, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5001, Narration: "A", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "B", Reference: "R"},
		{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "A", Reference: "S"},
	}
	seen := map[string]int{}
	for i := range variants {
		rows := []Row{variants[i]}
		assignKeys(rows)
		if prev, dup := seen[rows[0].ExternalID]; dup {
			t.Errorf("variants %d and %d collide", prev, i)
		}
		seen[rows[0].ExternalID] = i
	}
}

func TestAssignKeysShapeAndPrivacy(t *testing.T) {
	rows := []Row{{PostedOn: day("2026-01-05"), Amount: 5000, Narration: "SECRET NARRATION"}}
	assignKeys(rows)
	id := rows[0].ExternalID
	if !strings.HasPrefix(id, "csv:v1:") || len(id) != len("csv:v1:")+64 {
		t.Fatalf("unexpected key shape %q", id)
	}
	if strings.Contains(strings.ToLower(id), "secret") {
		t.Fatal("the key must not contain the narration")
	}
}

func TestAssignKeysIsOrderIndependentForDistinctRows(t *testing.T) {
	r1 := Row{PostedOn: day("2026-01-05"), Amount: 100, Narration: "A"}
	r2 := Row{PostedOn: day("2026-01-06"), Amount: 200, Narration: "B"}
	x, y := []Row{r1, r2}, []Row{r2, r1}
	assignKeys(x)
	assignKeys(y)
	if x[0].ExternalID != y[1].ExternalID || x[1].ExternalID != y[0].ExternalID {
		t.Fatal("a bank exporting newest-first must produce the same keys")
	}
}
