// internal/providersync/handler.go
package providersync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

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

	// maxPages bounds one run, so a provider that never stops paginating cannot hold a worker.
	maxPages  = 20
	maxCursor = 500 // matches the provider_connections.cursor CHECK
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
	Pages        int `json:"pages"`
}

// NewHandler returns the sync_provider handler. It fetches every page first (no database transaction is
// open during network calls), then stores all rows, the new cursor and the audit row in one
// transaction, so a failed run changes nothing. Errors carry only a fixed class: provider text and row
// contents never reach last_error.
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

		rows, lastCursor, pages, err := fetchAll(ctx, prov, state)
		if err != nil {
			return err
		}

		return db.WithTx(ctx, pool, func(tx pgx.Tx) error {
			var one int
			if err := tx.QueryRow(ctx, `
				SELECT 1 FROM provider_connections
				WHERE id = $1 AND deleted_at IS NULL AND status = 'active' FOR UPDATE`, payload.ConnectionID).Scan(&one); err != nil {
				return jobs.Permanent(errors.New("connection no longer active"))
			}
			inserted, duplicate, err := led.InsertProviderRows(ctx, tx, state.BusinessID, state.AccountID, rows)
			switch {
			case errors.Is(err, ledger.ErrTransactionLimit):
				return jobs.Permanent(errors.New("transaction limit reached"))
			case errors.Is(err, ledger.ErrInvalidProviderRow):
				var rowErr *ledger.ProviderRowError
				if errors.As(err, &rowErr) {
					return jobs.Permanent(fmt.Errorf("provider returned an invalid row at index %d", rowErr.Index))
				}
				return jobs.Permanent(errors.New("provider returned an invalid row"))
			case errors.Is(err, ledger.ErrNotFound):
				return jobs.Permanent(errors.New("account no longer available"))
			case err != nil:
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE provider_connections SET cursor = $2, updated_at = now() WHERE id = $1`,
				payload.ConnectionID, lastCursor); err != nil {
				return err
			}
			return audit.Write(ctx, tx, audit.Event{
				BusinessID: &state.BusinessID, EntityType: "provider_connection", EntityID: payload.ConnectionID.String(),
				Action: "sync_provider", Result: audit.ResultAllowed, RequestID: "job:" + job.ID.String(),
				After: syncAudit{RowsFetched: len(rows), RowsInserted: inserted, RowsDup: duplicate, Pages: pages},
			})
		})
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
	return s, err
}

// fetchAll reads pages from the stored cursor to the end. It returns the cursor of the last page read,
// so the next run starts there and still sees rows the provider appends to it.
func fetchAll(ctx context.Context, prov provider.Provider, s syncState) (rows []ledger.ProviderRow, lastCursor string, pages int, err error) {
	cursor := s.Cursor
	for pages < maxPages {
		page, err := prov.Fetch(ctx, s.ExternalRef, cursor)
		if err != nil {
			return nil, "", 0, errors.New("provider fetch failed")
		}
		pages++
		for _, t := range page.Transactions {
			rows = append(rows, ledger.ProviderRow{ExternalID: t.ExternalID, PostedOn: t.PostedOn, AmountKobo: t.AmountKobo, Narration: t.Narration})
		}
		lastCursor = cursor
		if page.NextCursor == "" {
			if len(lastCursor) > maxCursor {
				return nil, "", 0, jobs.Permanent(errors.New("provider returned an oversized cursor"))
			}
			return rows, lastCursor, pages, nil
		}
		cursor = page.NextCursor
	}
	return nil, "", 0, jobs.Permanent(errors.New("provider returned too many pages"))
}
