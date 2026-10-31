// internal/alerts/queries.go
package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
)

const (
	// ListLimit caps one list response; the index on (business_id, created_at, id) serves the ordering.
	ListLimit = 100

	actionAcknowledge = "acknowledge_alert"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	// ErrResolved means the alert has already closed, so there is nothing left to acknowledge.
	ErrResolved = errors.New("alert is resolved")
	// ErrSeverityChanged means the alert's severity is not the one the caller saw, so nothing was acknowledged.
	ErrSeverityChanged = errors.New("alert severity changed")
	ErrInternal        = errors.New("internal error")
)

// SeverityChangedError carries the alert as it is now, so the client can show it and ask again.
type SeverityChangedError struct{ Current Alert }

func (e *SeverityChangedError) Error() string        { return ErrSeverityChanged.Error() }
func (e *SeverityChangedError) Is(target error) bool { return target == ErrSeverityChanged }

// internalError keeps the cause for the server log while exposing only ErrInternal to callers.
type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }

// Caller identifies who is acting. Acknowledge re-reads the real role inside its own transaction.
type Caller struct {
	UserID    uuid.UUID
	RequestID string
}

// alertColumns is the select list shared by every read. The last column is the first forecast day of the
// alert's run, which is NULL when retention has pruned the run's points.
const alertColumns = `
	a.id, a.business_id, a.forecast_run_id, a.kind, a.severity, a.status, a.first_breach_day, a.reserve_kobo,
	a.lower_kobo, a.median_kobo, a.acknowledged_by, a.acknowledged_at, a.acknowledged_severity, a.resolved_at, a.created_at, a.updated_at,
	(SELECT MIN(p.day) FROM forecast_points p WHERE p.run_id = a.forecast_run_id AND p.business_id = a.business_id)`

func scanAlert(row pgx.Row) (Alert, error) {
	var a Alert
	var firstDay *time.Time
	if err := row.Scan(&a.ID, &a.BusinessID, &a.ForecastRunID, &a.Kind, &a.Severity, &a.Status, &a.FirstBreachDay, &a.ReserveKobo,
		&a.LowerKobo, &a.MedianKobo, &a.AcknowledgedBy, &a.AcknowledgedAt, &a.AcknowledgedSeverity, &a.ResolvedAt, &a.CreatedAt, &a.UpdatedAt, &firstDay); err != nil {
		return Alert{}, err
	}
	a.Summary = summarize(a.FirstBreachDay, firstDay != nil && firstDay.Equal(a.FirstBreachDay))
	return a, nil
}

func expose(err error) error {
	if err == nil {
		return nil
	}
	var changed *SeverityChangedError
	if errors.As(err, &changed) {
		return changed
	}
	for _, known := range []error{ErrNotFound, ErrForbidden, ErrResolved, authz.ErrNoMembership} {
		if errors.Is(err, known) {
			return known
		}
	}
	return &internalError{cause: err}
}

// List returns the business's alerts in the given statuses, newest first, at most ListLimit. The handler
// has already authorized the caller; every row is still scoped by business_id.
func (s *Service) List(ctx context.Context, businessID uuid.UUID, statuses []string) ([]Alert, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+alertColumns+`
		FROM alerts a WHERE a.business_id = $1 AND a.status = ANY($2)
		ORDER BY a.created_at DESC, a.id DESC LIMIT $3`, businessID, statuses, ListLimit)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, expose(err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, expose(err)
	}
	return out, nil
}

// requireRole locks the live business row, re-reads the caller's membership under a share lock and
// enforces action against the role actually stored.
func requireRole(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) error {
	var live int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, businessID).Scan(&live); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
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

// Acknowledge marks an open alert as seen by the caller, at the severity the caller saw. If the alert's
// severity is no longer expectedSeverity, nothing changes and the result is a *SeverityChangedError. An
// already acknowledged alert is returned as it is, keeping the first acknowledger, time and severity, whatever
// expectedSeverity says. A resolved alert is ErrResolved. An id that is unknown or belongs to another
// business is ErrNotFound, whichever it is.
func (s *Service) Acknowledge(ctx context.Context, c Caller, businessID, alertID uuid.UUID, expectedSeverity string) (Alert, error) {
	var out Alert
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := requireRole(ctx, tx, c, businessID, authz.AcknowledgeAlert); err != nil {
			return err
		}
		var status, severity string
		if err := tx.QueryRow(ctx, `SELECT status, severity FROM alerts WHERE business_id = $1 AND id = $2 FOR UPDATE`, businessID, alertID).Scan(&status, &severity); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		switch status {
		case StatusResolved:
			return ErrResolved
		case StatusOpen:
			if severity != expectedSeverity {
				current, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertColumns+` FROM alerts a WHERE a.business_id = $1 AND a.id = $2`, businessID, alertID))
				if err != nil {
					return err
				}
				return &SeverityChangedError{Current: current}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE alerts SET status = $3, acknowledged_by = $4, acknowledged_at = now(), acknowledged_severity = $5, updated_at = now()
				WHERE business_id = $1 AND id = $2`, businessID, alertID, StatusAcknowledged, c.UserID, severity); err != nil {
				return err
			}
			if err := audit.Write(ctx, tx, audit.Event{
				BusinessID: &businessID, UserID: &c.UserID, EntityType: entityAlert, EntityID: alertID.String(),
				Action: actionAcknowledge, Result: audit.ResultAllowed, RequestID: c.RequestID,
				Before: map[string]any{"status": StatusOpen},
				After:  map[string]any{"status": StatusAcknowledged, "acknowledged_by": c.UserID, "acknowledged_severity": severity},
			}); err != nil {
				return err
			}
		}
		var err error
		out, err = scanAlert(tx.QueryRow(ctx, `SELECT `+alertColumns+` FROM alerts a WHERE a.business_id = $1 AND a.id = $2`, businessID, alertID))
		return err
	})
	if err != nil {
		return Alert{}, expose(err)
	}
	return out, nil
}
