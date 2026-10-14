// internal/ingest/csv/key.go
package csvingest

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const keyVersion = "v1"

// Row is one validated statement line. Reference is used only for the dedupe key and is not stored.
type Row struct {
	Line       int
	PostedOn   time.Time
	Amount     money.Kobo
	Narration  string
	Reference  string
	ExternalID string
}

// assignKeys sets each row's ExternalID. Two rows share a key only if date, signed amount,
// lower-cased narration and lower-cased reference match AND they are the same occurrence number
// among identical rows in this file, so genuine repeats survive and a re-import reproduces the keys.
// Changing the tuple or its normalisation requires a new keyVersion, because old keys would stop matching.
func assignKeys(rows []Row) {
	seen := make(map[string]int, len(rows))
	for i := range rows {
		tuple := strings.Join([]string{
			keyVersion,
			rows[i].PostedOn.Format("2006-01-02"),
			strconv.FormatInt(int64(rows[i].Amount), 10),
			strings.ToLower(rows[i].Narration),
			strings.ToLower(rows[i].Reference),
		}, "\x1f")
		seen[tuple]++
		sum := sha256.Sum256([]byte(tuple + "\x1f" + strconv.Itoa(seen[tuple])))
		rows[i].ExternalID = "csv:" + keyVersion + ":" + hex.EncodeToString(sum[:])
	}
}
