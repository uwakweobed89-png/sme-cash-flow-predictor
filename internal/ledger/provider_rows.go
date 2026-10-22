// internal/ledger/provider_rows.go
package ledger

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	maxProviderNarrationRunes = 500
	maxProviderExternalID     = 200
	earliestProviderYear      = 2000
)

// ErrBalanceRange means the insert would take the account balance outside the int64 range.
var ErrBalanceRange = errors.New("account balance out of range")

// ErrInvalidProviderRow means a provider row failed validation; nothing was stored.
var ErrInvalidProviderRow = errors.New("invalid provider row")

// ProviderRowError names the offending row by index only: row text could carry customer data into logs.
type ProviderRowError struct{ Index int }

func (e *ProviderRowError) Error() string        { return fmt.Sprintf("invalid provider row at index %d", e.Index) }
func (e *ProviderRowError) Is(target error) bool { return target == ErrInvalidProviderRow }

// ProviderRow is one transaction fetched from a provider, in kobo.
type ProviderRow struct {
	ExternalID string
	PostedOn   time.Time
	AmountKobo int64
	Narration  string
}

const insertProviderRowsSQL = `
	INSERT INTO transactions
		(business_id, account_id, source, external_id, posted_on, amount_kobo, narration,
		 category, category_rule, categorizer_version)
	SELECT $1::uuid, $2::uuid, 'provider', r.external_id, r.posted_on, r.amount_kobo, r.narration,
	       r.category, r.rule, $9::int
	FROM unnest($3::text[], $4::date[], $5::bigint[], $6::text[], $7::text[], $8::text[])
	     AS r(external_id, posted_on, amount_kobo, narration, category, rule)
	ON CONFLICT (account_id, source, external_id) DO NOTHING`

// storedCounts takes the creator's advisory lock, then counts the business's stored transactions and
// the creator's transactions across every business they created, deleted ones included (soft delete
// keeps the rows, so the ceiling must too). The lock serialises that creator's writers, so two cannot
// pass the caps together.
func storedCounts(ctx context.Context, tx pgx.Tx, businessID uuid.UUID) (stored, userStored int, err error) {
	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended((SELECT created_by::text FROM businesses WHERE id = $1), 1))`, businessID); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE business_id = $1`, businessID).Scan(&stored); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM transactions t JOIN businesses b ON b.id = t.business_id
		WHERE b.created_by = (SELECT created_by FROM businesses WHERE id = $1)`, businessID).Scan(&userStored); err != nil {
		return 0, 0, err
	}
	return stored, userStored, nil
}

// ValidProviderRow reports whether r may be stored. The sync handler uses it to skip bad rows instead of
// letting one poison row block a whole connection.
func ValidProviderRow(r ProviderRow, now time.Time) bool {
	return validExternalID(r.ExternalID) && r.AmountKobo != 0 &&
		r.AmountKobo >= -int64(money.MaxKobo) && r.AmountKobo <= int64(money.MaxKobo) &&
		r.PostedOn.Year() >= earliestProviderYear && !r.PostedOn.After(now.AddDate(0, 0, 1))
}

// validExternalID rejects ids Postgres cannot store as text (NUL, invalid UTF-8) as well as empty or
// oversized ones, so they fail as bad rows and not as retryable database errors.
func validExternalID(id string) bool {
	return len(id) >= 1 && len(id) <= maxProviderExternalID && utf8.ValidString(id) && !strings.ContainsRune(id, 0)
}

// InsertProviderRows stores rows fetched from a provider inside the caller's transaction, so the caller
// can advance its cursor atomically. It validates every row, locks the account, enforces the same row
// caps as a CSV import, inserts with ON CONFLICT DO NOTHING (the first write for an external id wins),
// and range-checks the resulting balance. On any error nothing is stored once the caller rolls back.
func (s *Service) InsertProviderRows(ctx context.Context, tx pgx.Tx, businessID, accountID uuid.UUID, rows []ProviderRow) (inserted, duplicate int, err error) {
	now := s.now()
	for i, r := range rows {
		if !ValidProviderRow(r, now) {
			return 0, 0, &ProviderRowError{Index: i}
		}
	}

	// FOR UPDATE serialises writers into one account so the balance check below sees every committed row.
	var one int
	if err := tx.QueryRow(ctx, `
		SELECT 1 FROM financial_accounts a JOIN businesses b ON b.id = a.business_id
		WHERE a.id = $1 AND a.business_id = $2 AND a.deleted_at IS NULL AND b.deleted_at IS NULL
		FOR UPDATE OF a`, accountID, businessID).Scan(&one); err != nil {
		return 0, 0, notFoundOr(err)
	}

	sorted := append([]ProviderRow(nil), rows...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ExternalID < sorted[j].ExternalID })
	externalIDs := make([]string, len(sorted))
	days := make([]time.Time, len(sorted))
	amounts := make([]int64, len(sorted))
	narrations := make([]string, len(sorted))
	categories := make([]string, len(sorted))
	ruleIDs := make([]string, len(sorted))
	for i, r := range sorted {
		narration := truncateRunes(csvingest.CleanText(r.Narration), maxProviderNarrationRunes)
		category, ruleID := Categorize(narration, money.Kobo(r.AmountKobo))
		externalIDs[i], days[i], amounts[i], narrations[i] = r.ExternalID, r.PostedOn, r.AmountKobo, narration
		categories[i], ruleIDs[i] = string(category), ruleID
	}

	stored, userStored, err := storedCounts(ctx, tx, businessID)
	if err != nil {
		return 0, 0, err
	}
	var fresh int
	if err := tx.QueryRow(ctx, `
		SELECT count(DISTINCT r.external_id) FROM unnest($2::text[]) AS r(external_id)
		WHERE NOT EXISTS (SELECT 1 FROM transactions t WHERE t.account_id = $1 AND t.source = 'provider' AND t.external_id = r.external_id)`,
		accountID, externalIDs).Scan(&fresh); err != nil {
		return 0, 0, err
	}
	if stored+fresh > s.limits.MaxTransactions || userStored+fresh > s.limits.MaxTransactionsPerUser {
		return 0, 0, ErrTransactionLimit
	}

	tag, err := tx.Exec(ctx, insertProviderRowsSQL,
		businessID, accountID, externalIDs, days, amounts, narrations, categories, ruleIDs, CategorizerVersion)
	if err != nil {
		return 0, 0, err
	}
	if _, err := accountBalance(ctx, tx, businessID, accountID); err != nil {
		if errors.Is(err, errBalanceRange) {
			return 0, 0, ErrBalanceRange
		}
		return 0, 0, err
	}
	inserted = int(tag.RowsAffected())
	return inserted, len(rows) - inserted, nil
}

// truncateRunes cuts s to at most limit runes, so a long provider narration is kept (shortened) and not dropped.
func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}
