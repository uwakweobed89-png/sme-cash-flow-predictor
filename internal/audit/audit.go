package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

const detachedWriteTimeout = 5 * time.Second

const (
	ResultAllowed = "allowed"
	ResultDenied  = "denied"
)

type Event struct {
	BusinessID *uuid.UUID
	UserID     *uuid.UUID
	EntityType string
	EntityID   string
	Action     string
	Result     string
	RequestID  string
	Before     any
	After      any
}

// Execer is satisfied by *pgxpool.Pool and pgx.Tx, so callers can audit inside their transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Write appends one audit row. Callers must log the returned error server-side and never return it to clients.
// Before and After must be sanitized state snapshots; never pass secrets or raw request bodies.
func Write(ctx context.Context, q Execer, e Event) error {
	if e.Result != ResultAllowed && e.Result != ResultDenied {
		return errors.New("audit: result must be allowed or denied")
	}
	before, err := marshalState(e.Before)
	if err != nil {
		return err
	}
	after, err := marshalState(e.After)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_events
			(business_id, user_id, entity_type, entity_id, action, result, before_state, after_state, request_id)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9)`,
		e.BusinessID, e.UserID, e.EntityType, e.EntityID, e.Action, e.Result, before, after, e.RequestID)
	if err != nil {
		return fmt.Errorf("audit: write event: %w", err)
	}
	return nil
}

// WriteDetached appends a denied or allowed row that must survive a client disconnect:
// it ignores cancellation of ctx (values are kept) and applies its own 5s bound.
func WriteDetached(ctx context.Context, q Execer, e Event) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), detachedWriteTimeout)
	defer cancel()
	return Write(ctx, q, e)
}

func marshalState(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("audit: marshal state: %w", err)
	}
	return b, nil
}
