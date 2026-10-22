// internal/providersync/handler.go
package providersync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
)

const (
	JobType = connections.SyncJobType

	// maxPages bounds one run. A longer history is finished by the next run, which resumes from the
	// stored cursor, so a long backfill progresses instead of failing forever.
	maxPages = 20
	// maxPageRows bounds what one provider page may make us hold and insert at once.
	maxPageRows = 1000
	maxCursor   = 500 // matches the provider_connections.cursor CHECK
)

// Spec is the worker configuration for sync_provider (architecture section 10): 5 attempts,
// backoff 1 minute to 6 hours, 5 minute timeout. The caller sets Handler.
var Spec = jobs.Spec{
	Timeout: 5 * time.Minute, MaxAttempts: connections.SyncMaxAttempts,
	BackoffBase: time.Minute, BackoffMax: 6 * time.Hour,
}

type syncState struct {
	BusinessID, AccountID uuid.UUID
	Provider, ExternalRef string
	Cursor                string
}

type syncAudit struct {
	RowsFetched  int `json:"rows_fetched"`
	RowsInserted int `json:"rows_inserted"`
	RowsDup      int `json:"rows_duplicate"`
	RowsSkipped  int `json:"rows_skipped"`
}

// NewHandler returns the sync_provider handler. It reads the provider one page at a time and commits each
// page with its cursor and an audit row in one transaction, so progress survives a later failure and a
// long history is finished across runs. Rows that fail validation are skipped and counted, not fatal, so
// one bad row cannot block a connection. Errors carry only a fixed class: provider text, driver text and
// row contents never reach last_error.
func NewHandler(pool *pgxpool.Pool, reg *provider.Registry, led *ledger.Service) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload connections.SyncPayload
		dec := json.NewDecoder(bytes.NewReader(job.Payload))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&payload); err != nil {
			return jobs.Permanent(errors.New("malformed job payload"))
		}

		state, err := loadState(ctx, pool, payload.ConnectionID)
		if err != nil {
			return err
		}
		prov, ok := reg.Get(state.Provider)
		if !ok {
			return jobs.Permanent(errors.New("provider not available"))
		}

		cursor := state.Cursor
		for range maxPages {
			page, err := prov.Fetch(ctx, state.ExternalRef, cursor)
			if err != nil {
				return errors.New("provider fetch failed")
			}
			if len(page.Transactions) > maxPageRows {
				return jobs.Permanent(errors.New("provider returned an oversized page"))
			}
			if err := commitPage(ctx, pool, led, state, payload.ConnectionID, job.ID, cursor, page.Transactions); err != nil {
				return err
			}
			if page.NextCursor == "" {
				return nil
			}
			if !validCursor(page.NextCursor) {
				return jobs.Permanent(errors.New("provider returned an invalid cursor"))
			}
			cursor = page.NextCursor
		}
		return nil
	}
}

func validCursor(c string) bool {
	return len(c) <= maxCursor && utf8.ValidString(c) && !strings.ContainsRune(c, 0)
}

// commitPage stores one page, moves the cursor to it and writes the audit row, in one transaction.
func commitPage(ctx context.Context, pool *pgxpool.Pool, led *ledger.Service, s syncState, connectionID, jobID uuid.UUID, cursor string, fetched []provider.Transaction) error {
	now := time.Now()
	valid := make([]ledger.ProviderRow, 0, len(fetched))
	for _, t := range fetched {
		row := ledger.ProviderRow{ExternalID: t.ExternalID, PostedOn: t.PostedOn, AmountKobo: t.AmountKobo, Narration: t.Narration}
		if ledger.ValidProviderRow(row, now) {
			valid = append(valid, row)
		}
	}
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var one int
		err := tx.QueryRow(ctx, `
			SELECT 1 FROM provider_connections
			WHERE id = $1 AND deleted_at IS NULL AND status = 'active' FOR UPDATE`, connectionID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return jobs.Permanent(errors.New("connection no longer active"))
		}
		if err != nil {
			return err
		}
		inserted, duplicate, err := led.InsertProviderRows(ctx, tx, s.BusinessID, s.AccountID, valid)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE provider_connections SET cursor = $2, updated_at = now() WHERE id = $1`, connectionID, cursor); err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Event{
			BusinessID: &s.BusinessID, EntityType: "provider_connection", EntityID: connectionID.String(),
			Action: "sync_provider", Result: audit.ResultAllowed, RequestID: "job:" + jobID.String(),
			After: syncAudit{RowsFetched: len(fetched), RowsInserted: inserted, RowsDup: duplicate, RowsSkipped: len(fetched) - len(valid)},
		})
	})
	return classify(err)
}

// classify maps an error to a fixed class. Anything unrecognised is wrapped as opaque, so its text (which a
// driver can fill with provider-controlled values) is logged but never stored.
func classify(err error) error {
	switch {
	case err == nil:
		return nil
	case jobs.IsPermanent(err):
		return err
	case errors.Is(err, ledger.ErrTransactionLimit):
		return jobs.Permanent(errors.New("transaction limit reached"))
	case errors.Is(err, ledger.ErrBalanceRange):
		return jobs.Permanent(errors.New("account balance out of range"))
	case errors.Is(err, ledger.ErrInvalidProviderRow):
		return jobs.Permanent(errors.New("provider returned an invalid row"))
	case errors.Is(err, ledger.ErrNotFound):
		return jobs.Permanent(errors.New("account no longer available"))
	default:
		return jobs.Opaque(err, "database error")
	}
}

func loadState(ctx context.Context, pool *pgxpool.Pool, connectionID uuid.UUID) (syncState, error) {
	var s syncState
	err := pool.QueryRow(ctx, `
		SELECT c.business_id, c.account_id, c.provider, c.external_ref, c.cursor
		FROM provider_connections c
		JOIN financial_accounts a ON a.id = c.account_id AND a.business_id = c.business_id
		JOIN businesses b ON b.id = c.business_id
		WHERE c.id = $1 AND c.deleted_at IS NULL AND c.status = 'active'
		  AND a.deleted_at IS NULL AND b.deleted_at IS NULL`, connectionID).
		Scan(&s.BusinessID, &s.AccountID, &s.Provider, &s.ExternalRef, &s.Cursor)
	if errors.Is(err, pgx.ErrNoRows) {
		return syncState{}, jobs.Permanent(errors.New("connection not found or not active"))
	}
	if err != nil {
		return syncState{}, jobs.Opaque(err, "database error")
	}
	return s, nil
}
