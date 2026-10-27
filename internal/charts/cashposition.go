// internal/charts/cashposition.go
package charts

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	MinPositionDays = 7
	MaxPositionDays = 365
)

// BalancePoint is the end-of-day balance of all live accounts on Day.
type BalancePoint struct {
	Day         time.Time `json:"day"`
	BalanceKobo int64     `json:"balance_kobo"`
}

// CashPosition is the daily balance series ending on asOf.
type CashPosition struct {
	State    State          `json:"state"`
	Currency string         `json:"currency"`
	Points   []BalancePoint `json:"points"`
}

// positionSQL builds the window's daily balances in one statement (one snapshot). The balance before the
// window is opening balances plus every earlier transaction; each day then adds that day's net flow. The
// has_history column is true when any live account has a transaction up to asOf; a business without one is
// reported empty rather than as a flat run of one value. sum()::bigint and the final cast error on overflow
// instead of wrapping.
const positionSQL = `
	WITH live AS (
		SELECT id, opening_balance_kobo FROM financial_accounts
		WHERE business_id = $1 AND deleted_at IS NULL
	), flows AS (
		SELECT t.posted_on, t.amount_kobo FROM transactions t
		JOIN live a ON a.id = t.account_id
		WHERE t.business_id = $1 AND t.posted_on <= $2::date
	), base AS (
		SELECT COALESCE((SELECT sum(opening_balance_kobo) FROM live), 0)
		     + COALESCE((SELECT sum(amount_kobo) FROM flows WHERE posted_on < $3::date), 0) AS kobo
	), per_day AS (
		SELECT posted_on, sum(amount_kobo)::bigint AS net FROM flows
		WHERE posted_on >= $3::date GROUP BY posted_on
	)
	SELECT d.day::date,
	       (SELECT kobo FROM base) + sum(COALESCE(p.net, 0)) OVER (ORDER BY d.day),
	       EXISTS (SELECT 1 FROM flows)
	FROM generate_series($3::date, $2::date, interval '1 day') AS d(day)
	LEFT JOIN per_day p ON p.posted_on = d.day::date
	ORDER BY d.day`

// CashPosition returns the end-of-day balance for each of the last days days up to yesterday UTC.
func (s *Service) CashPosition(ctx context.Context, businessID uuid.UUID, days int) (CashPosition, error) {
	if days < MinPositionDays || days > MaxPositionDays {
		return CashPosition{}, ErrInvalid
	}
	points, err := s.balanceSeries(ctx, businessID, s.asOf(), days)
	if err != nil {
		return CashPosition{}, err
	}
	out := CashPosition{State: StateEmpty, Currency: currency, Points: []BalancePoint{}}
	if len(points) > 0 {
		out.State, out.Points = StateOK, points
	}
	return out, nil
}

// balanceSeries returns the end-of-day balance for each of the days days ending on end. It returns no points
// (not a flat run) when the business has no live transaction up to end.
func (s *Service) balanceSeries(ctx context.Context, businessID uuid.UUID, end time.Time, days int) ([]BalancePoint, error) {
	start := end.AddDate(0, 0, -(days - 1))
	rows, err := s.pool.Query(ctx, positionSQL, businessID, end, start)
	if err != nil {
		return nil, fmt.Errorf("cash position query: %w", err)
	}
	defer rows.Close()

	points := make([]BalancePoint, 0, days)
	hasHistory := false
	for rows.Next() {
		var point BalancePoint
		var history bool
		if err := rows.Scan(&point.Day, &point.BalanceKobo, &history); err != nil {
			return nil, fmt.Errorf("cash position scan: %w", err)
		}
		hasHistory = history
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cash position rows: %w", err)
	}
	if !hasHistory {
		return []BalancePoint{}, nil
	}
	return points, nil
}
