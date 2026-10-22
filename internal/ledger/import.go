// internal/ledger/import.go
package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	// importTxTimeout bounds the whole import transaction (lock waits included), so the response is
	// written before the write deadline the handler sets.
	importTxTimeout        = 25 * time.Second
	importStatementTimeout = "20s"
	warnDateOrder          = "date_order_unconfirmed"
)

type ImportResult struct {
	ImportID      uuid.UUID   `json:"import_id"`
	RowsTotal     int         `json:"rows_total"`
	RowsInserted  int         `json:"rows_inserted"`
	RowsDuplicate int         `json:"rows_duplicate"`
	Balance       money.Money `json:"balance"`
	Warnings      []string    `json:"warnings"`
}

// importState is the audit snapshot: ids, hashes and counts only, never narrations or amounts.
type importState struct {
	ImportID      uuid.UUID `json:"import_id"`
	AccountID     uuid.UUID `json:"account_id"`
	FileSHA256    string    `json:"file_sha256"`
	Bytes         int       `json:"bytes"`
	RowsTotal     int       `json:"rows_total"`
	RowsInserted  int       `json:"rows_inserted"`
	RowsDuplicate int       `json:"rows_duplicate"`
}

const insertTransactionsSQL = `
	INSERT INTO transactions
		(business_id, account_id, source, external_id, posted_on, amount_kobo, narration,
		 category, category_rule, categorizer_version, import_id)
	SELECT $1::uuid, $2::uuid, 'csv', r.external_id, r.posted_on, r.amount_kobo, r.narration,
	       r.category, r.rule, $9::int, $10::uuid
	FROM unnest($3::text[], $4::date[], $5::bigint[], $6::text[], $7::text[], $8::text[])
	     AS r(external_id, posted_on, amount_kobo, narration, category, rule)
	ON CONFLICT (account_id, source, external_id) DO NOTHING`

// ImportCSV validates the whole file, then stores it in one transaction. Re-importing the same
// transactions inserts nothing and leaves the balance unchanged (the dedupe key and the unique
// constraint make the second run a no-op). Any invalid row rejects the file with *RejectedError.
func (s *Service) ImportCSV(ctx context.Context, c Caller, businessID, accountID uuid.UUID, data []byte) (ImportResult, error) {
	release, err := s.AcquireImportSlot(businessID)
	if err != nil {
		return ImportResult{}, err
	}
	defer release()
	return s.importHoldingSlot(ctx, c, businessID, accountID, data)
}

// AcquireImportSlot takes one of the bounded import slots without blocking and returns ErrBusy when
// none is free or this business already has an import running in this process. One import per
// business keeps a single tenant from holding several slots. Callers that read an upload body must
// acquire first, so that the slots also bound the memory held by uploads, and then call
// ImportCSVHoldingSlot. The per-business guard is per process; across instances the account row
// lock in the import transaction is what serialises writers.
func (s *Service) AcquireImportSlot(businessID uuid.UUID) (release func(), err error) {
	s.mu.Lock()
	if _, busy := s.inFlight[businessID]; busy {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	select {
	case s.slots <- struct{}{}:
		s.inFlight[businessID] = struct{}{}
		s.mu.Unlock()
	default:
		s.mu.Unlock()
		return nil, ErrBusy
	}
	return func() {
		s.mu.Lock()
		delete(s.inFlight, businessID)
		s.mu.Unlock()
		<-s.slots
	}, nil
}

// AcquireUpload reserves capacity to buffer one upload body, one at a time per user and
// maxConcurrentUploads in all, and returns ErrBusy otherwise. It is separate from the import slots so
// that a slow upload holds memory only, never an import slot.
func (s *Service) AcquireUpload(userID uuid.UUID) (release func(), err error) {
	s.mu.Lock()
	if _, busy := s.uploadUsers[userID]; busy {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	select {
	case s.uploads <- struct{}{}:
		s.uploadUsers[userID] = struct{}{}
		s.mu.Unlock()
	default:
		s.mu.Unlock()
		return nil, ErrBusy
	}
	return func() {
		s.mu.Lock()
		delete(s.uploadUsers, userID)
		s.mu.Unlock()
		<-s.uploads
	}, nil
}

// importHoldingSlot is ImportCSV for a caller that already holds a slot from AcquireImportSlot.
func (s *Service) importHoldingSlot(ctx context.Context, c Caller, businessID, accountID uuid.UUID, data []byte) (ImportResult, error) {
	parsed := csvingest.Parse(data, s.now(), csvingest.DefaultLimits())
	if !parsed.OK() {
		return ImportResult{}, &RejectedError{Errors: parsed.Errors, Truncated: parsed.Truncated}
	}

	// A fixed insertion order stops two overlapping imports from locking the same keys in
	// opposite orders and deadlocking.
	rows := append([]csvingest.Row(nil), parsed.Rows...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ExternalID < rows[j].ExternalID })
	externalIDs := make([]string, len(rows))
	days := make([]time.Time, len(rows))
	amounts := make([]int64, len(rows))
	narrations := make([]string, len(rows))
	categories := make([]string, len(rows))
	ruleIDs := make([]string, len(rows))
	for i, row := range rows {
		category, ruleID := Categorize(row.Narration, row.Amount)
		externalIDs[i], days[i], amounts[i], narrations[i] = row.ExternalID, row.PostedOn, int64(row.Amount), row.Narration
		categories[i], ruleIDs[i] = string(category), ruleID
	}
	sum := sha256.Sum256(data)
	fileHash := hex.EncodeToString(sum[:])

	result := ImportResult{ImportID: uuid.New(), RowsTotal: len(rows), Warnings: []string{}}
	if parsed.NumericDates && !parsed.DayFirstProven {
		result.Warnings = append(result.Warnings, warnDateOrder)
	}

	ctx, cancel := context.WithTimeout(ctx, importTxTimeout)
	defer cancel()
	var refused error
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '`+importStatementTimeout+`'`); err != nil {
			return err
		}
		if err := requireRole(ctx, tx, c, businessID, authz.ImportTransactions); err != nil {
			return err
		}
		// FOR UPDATE serialises imports into one account, so the range check on the balance below sees
		// every committed row. A shared lock let two imports each pass the check and overflow together.
		var one int
		if err := tx.QueryRow(ctx, `
			SELECT 1 FROM financial_accounts WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL FOR UPDATE`,
			accountID, businessID).Scan(&one); err != nil {
			return notFoundOr(err)
		}
		var recent int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM imports WHERE business_id = $1 AND created_at > now() - interval '1 hour'`,
			businessID).Scan(&recent); err != nil {
			return err
		}
		if recent >= s.limits.ImportsPerHour {
			return ErrImportRateLimit
		}
		// Refuse an import that would pass the row cap before inserting anything, so a business at its
		// cap cannot cause insert-and-rollback churn. The refusal is committed as an import row with no
		// inserted rows, so repeated attempts still count toward the hourly cap.
		if _, err := tx.Exec(ctx, `
			SELECT pg_advisory_xact_lock(hashtextextended((SELECT created_by::text FROM businesses WHERE id = $1), 1))`, businessID); err != nil {
			return err
		}
		var stored, fresh int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE business_id = $1`, businessID).Scan(&stored); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM unnest($2::text[]) AS r(external_id)
			WHERE NOT EXISTS (SELECT 1 FROM transactions t WHERE t.account_id = $1 AND t.source = 'csv' AND t.external_id = r.external_id)`,
			accountID, externalIDs).Scan(&fresh); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO imports (id, business_id, account_id, uploaded_by, file_sha256, byte_size, rows_total)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			result.ImportID, businessID, accountID, c.UserID, fileHash, len(data), len(rows)); err != nil {
			return err
		}
		// Count by creator, deleted businesses included: soft delete keeps the rows, so the ceiling must too.
		// The creator lock (taken above) serialises their imports across businesses, so two cannot pass together.
		var userStored int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM transactions t JOIN businesses b ON b.id = t.business_id
			WHERE b.created_by = (SELECT created_by FROM businesses WHERE id = $1)`, businessID).Scan(&userStored); err != nil {
			return err
		}
		if stored+fresh > s.limits.MaxTransactions || userStored+fresh > s.limits.MaxTransactionsPerUser {
			refused = ErrTransactionLimit
			return nil
		}
		tag, err := tx.Exec(ctx, insertTransactionsSQL,
			businessID, accountID, externalIDs, days, amounts, narrations, categories, ruleIDs,
			CategorizerVersion, result.ImportID)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE business_id = $1`, businessID).Scan(&stored); err != nil {
			return err
		}
		if stored > s.limits.MaxTransactions {
			return ErrTransactionLimit // lost a race with another writer: roll the whole import back
		}
		result.RowsInserted = int(tag.RowsAffected())
		result.RowsDuplicate = len(rows) - result.RowsInserted
		if _, err := tx.Exec(ctx, `UPDATE imports SET rows_inserted = $2, rows_duplicate = $3 WHERE id = $1`,
			result.ImportID, result.RowsInserted, result.RowsDuplicate); err != nil {
			return err
		}
		balance, err := accountBalance(ctx, tx, businessID, accountID)
		if err != nil {
			return err
		}
		result.Balance = money.NGN(balance)
		return auditAllowed(ctx, tx, c, businessID, "import", result.ImportID.String(), string(authz.ImportTransactions), nil,
			importState{
				ImportID: result.ImportID, AccountID: accountID, FileSHA256: fileHash, Bytes: len(data),
				RowsTotal: result.RowsTotal, RowsInserted: result.RowsInserted, RowsDuplicate: result.RowsDuplicate,
			})
	})
	if err != nil {
		return ImportResult{}, expose(err)
	}
	if refused != nil {
		return ImportResult{}, refused
	}
	return result, nil
}
