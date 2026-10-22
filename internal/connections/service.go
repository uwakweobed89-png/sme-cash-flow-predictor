// internal/connections/service.go
package connections

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
)

const (
	// SyncJobType and SyncMaxAttempts are shared with the sync handler; they live here so the enqueuer
	// and the handler package do not import each other.
	SyncJobType     = "sync_provider"
	SyncMaxAttempts = 5

	maxExternalRef  = 200
	uniqueViolation = "23505"
	maxListed       = 100
)

var (
	ErrNotFound         = errors.New("not found")
	ErrForbidden        = errors.New("forbidden")
	ErrUnknownProvider  = errors.New("unknown provider")
	ErrInvalidReference = errors.New("invalid provider account reference")
	ErrConnectionExists = errors.New("connection already exists")
	ErrInternal         = errors.New("internal error")
)

type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }

// Caller identifies who is acting. Every write re-reads the real role inside its own transaction.
type Caller struct {
	UserID    uuid.UUID
	RequestID string
}

type Connection struct {
	ID          uuid.UUID `json:"id"`
	AccountID   uuid.UUID `json:"account_id"`
	Provider    string    `json:"provider"`
	ExternalRef string    `json:"external_ref"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

// SyncPayload is the sync_provider job payload.
type SyncPayload struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	WindowStart  time.Time `json:"window_start"`
	WindowEnd    time.Time `json:"window_end"`
}

// NewSyncJob returns the payload and idempotency key for syncing a connection over a window:
// sha256(connection_id + ":" + window_start + ":" + window_end) with RFC 3339 UTC times.
func NewSyncJob(connectionID uuid.UUID, windowStart, windowEnd time.Time) (payload []byte, key string) {
	start, end := windowStart.UTC(), windowEnd.UTC()
	payload, _ = json.Marshal(SyncPayload{ConnectionID: connectionID, WindowStart: start, WindowEnd: end})
	sum := sha256.Sum256([]byte(connectionID.String() + ":" + start.Format(time.RFC3339) + ":" + end.Format(time.RFC3339)))
	return payload, hex.EncodeToString(sum[:])
}

type Service struct {
	pool     *pgxpool.Pool
	queue    *jobs.Queue
	registry *provider.Registry
	now      func() time.Time
}

func NewService(pool *pgxpool.Pool, queue *jobs.Queue, registry *provider.Registry) *Service {
	return &Service{pool: pool, queue: queue, registry: registry, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

func expose(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{ErrNotFound, ErrForbidden, ErrUnknownProvider, ErrInvalidReference, ErrConnectionExists, authz.ErrNoMembership} {
		if errors.Is(err, known) {
			return known
		}
	}
	return &internalError{cause: err}
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// requireRole locks the live business row, re-reads the caller's membership under a share lock and
// enforces action against the role actually stored.
func requireRole(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) error {
	var live int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, businessID).Scan(&live); err != nil {
		return notFoundOr(err)
	}
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id = $1 AND user_id = $2 FOR SHARE`, businessID, c.UserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNoMembership
	}
	if err != nil {
		return err
	}
	stored, ok := authz.ParseRole(role)
	if !ok || !authz.Can(stored, action) {
		return ErrForbidden
	}
	return nil
}

func auditAllowed(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, entityID, action string, after any) error {
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, UserID: &c.UserID, EntityType: "provider_connection", EntityID: entityID,
		Action: action, Result: audit.ResultAllowed, RequestID: c.RequestID, After: after,
	})
}

type connectionState struct {
	ID          uuid.UUID `json:"id"`
	AccountID   uuid.UUID `json:"account_id"`
	Provider    string    `json:"provider"`
	ExternalRef string    `json:"external_ref"`
}

func cleanRef(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || len(ref) > maxExternalRef || !utf8.ValidString(ref) {
		return "", false
	}
	for _, r := range ref {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return ref, true
}

func (s *Service) Create(ctx context.Context, c Caller, businessID, accountID uuid.UUID, providerName, externalRef string) (Connection, error) {
	ref, ok := cleanRef(externalRef)
	if !ok {
		return Connection{}, ErrInvalidReference
	}
	if _, known := s.registry.Get(providerName); !known {
		return Connection{}, ErrUnknownProvider
	}
	var conn Connection
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := requireRole(ctx, tx, c, businessID, authz.ConnectProvider); err != nil {
			return err
		}
		var one int
		if err := tx.QueryRow(ctx, `
			SELECT 1 FROM financial_accounts WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL FOR SHARE`,
			accountID, businessID).Scan(&one); err != nil {
			return notFoundOr(err)
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO provider_connections (business_id, account_id, provider, external_ref, created_by)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, account_id, provider, external_ref, status, created_at`,
			businessID, accountID, providerName, ref, c.UserID).
			Scan(&conn.ID, &conn.AccountID, &conn.Provider, &conn.ExternalRef, &conn.Status, &conn.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return ErrConnectionExists
			}
			return err
		}
		return auditAllowed(ctx, tx, c, businessID, conn.ID.String(), string(authz.ConnectProvider),
			connectionState{ID: conn.ID, AccountID: accountID, Provider: providerName, ExternalRef: ref})
	})
	if err != nil {
		return Connection{}, expose(err)
	}
	return conn, nil
}

// List returns the business's live connections. The caller's role is checked by the route.
func (s *Service) List(ctx context.Context, businessID uuid.UUID) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, provider, external_ref, status, created_at
		FROM provider_connections WHERE business_id = $1 AND deleted_at IS NULL
		ORDER BY created_at, id LIMIT $2`, businessID, maxListed)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		if err := rows.Scan(&c.ID, &c.AccountID, &c.Provider, &c.ExternalRef, &c.Status, &c.CreatedAt); err != nil {
			return nil, expose(err)
		}
		out = append(out, c)
	}
	return out, expose(rows.Err())
}

// SyncNow enqueues a sync of the connection over today's UTC window. Repeated calls on the same day
// share one idempotency key, so they return the same job.
func (s *Service) SyncNow(ctx context.Context, c Caller, businessID, connectionID uuid.UUID) (uuid.UUID, error) {
	var jobID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := requireRole(ctx, tx, c, businessID, authz.TriggerManualSync); err != nil {
			return err
		}
		var one int
		if err := tx.QueryRow(ctx, `
			SELECT 1 FROM provider_connections
			WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL AND status = 'active' FOR SHARE`,
			connectionID, businessID).Scan(&one); err != nil {
			return notFoundOr(err)
		}
		day := s.now().UTC().Truncate(24 * time.Hour)
		payload, key := NewSyncJob(connectionID, day, day.Add(24*time.Hour))
		id, _, err := s.queue.Enqueue(ctx, tx, SyncJobType, payload, key, SyncMaxAttempts)
		if err != nil {
			return err
		}
		jobID = id
		return auditAllowed(ctx, tx, c, businessID, connectionID.String(), string(authz.TriggerManualSync), nil)
	})
	if err != nil {
		return uuid.Nil, expose(err)
	}
	return jobID, nil
}
