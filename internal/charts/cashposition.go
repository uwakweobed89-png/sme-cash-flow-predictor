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

	// MaxRangeDays is the most days one from/to request may cover (a year, leap year included).
	MaxRangeDays = 366

	dateLayout = "2006-01-02"
)

// earliestRangeDay is the first date a from/to request may start on. It is a sanity floor, not a data limit:
// the calendar learns how far back a business really goes from first_day.
var earliestRangeDay = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// BalancePoint is the end-of-day balance of all live accounts on Day.
type BalancePoint struct {
	Day         time.Time `json:"day"`
	BalanceKobo int64     `json:"balance_kobo"`
}

// CashPosition is a daily balance series. FirstDay is the date (YYYY-MM-DD) of the business's earliest live
// transaction, or null when it has none, so a client knows how far back the history goes.
type CashPosition struct {
	State    State          `json:"state"`
	Currency string         `json:"currency"`
	Points   []BalancePoint `json:"points"`
	FirstDay *string        `json:"first_day"`
}

// firstDaySQL finds the earliest transaction on a live account of the business. The business id is the only
// input and is bound as a parameter; transactions_listing_idx (business_id, posted_on) serves it.
const firstDaySQL = `
	SELECT min(t.posted_on) FROM transactions t
	JOIN financial_accounts a ON a.id = t.account_id
	WHERE t.business_id = $1 AND a.deleted_at IS NULL`

// positionSQL builds the window's daily balances in one statement (one snapshot). The balance before the
// window is opening balances plus every earlier transaction; each day then adds that day's net flow. The
// timestamp (not timestamptz) casts keep the day list independent of the session time zone. The has_history column is true when any live account has a transaction up to asOf; a business without one is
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
	FROM generate_series($3::date::timestamp, $2::date::timestamp, interval '1 day') AS d(day)
	LEFT JOIN per_day p ON p.posted_on = d.day::date
	ORDER BY d.day`

// CashPosition returns the end-of-day balance for each of the last days days up to yesterday UTC.
func (s *Service) CashPosition(ctx context.Context, businessID uuid.UUID, days int) (CashPosition, error) {
	if days < MinPositionDays || days > MaxPositionDays {
		return CashPosition{}, ErrInvalid
	}
	return s.position(ctx, businessID, s.asOf(), days)
}

// CashPositionRange returns the end-of-day balance for every day from from to to, both included. Both must be
// dates (the time of day is ignored), from must not be after to, to must not be after yesterday UTC, from must
// not be before 2000-01-01 and the window may cover at most MaxRangeDays days. Anything else is ErrInvalid.
func (s *Service) CashPositionRange(ctx context.Context, businessID uuid.UUID, from, to time.Time) (CashPosition, error) {
	from = from.UTC().Truncate(24 * time.Hour)
	to = to.UTC().Truncate(24 * time.Hour)
	if from.After(to) || to.After(s.asOf()) || from.Before(earliestRangeDay) {
		return CashPosition{}, ErrInvalid
	}
	days := int(to.Sub(from).Hours()/24) + 1
	if days > MaxRangeDays {
		return CashPosition{}, ErrInvalid
	}
	return s.position(ctx, businessID, to, days)
}

// position builds the series ending on end and adds the business's first transaction date.
func (s *Service) position(ctx context.Context, businessID uuid.UUID, end time.Time, days int) (CashPosition, error) {
	points, err := s.balanceSeries(ctx, businessID, end, days)
	if err != nil {
		return CashPosition{}, err
	}
	out := CashPosition{State: StateEmpty, Currency: currency, Points: []BalancePoint{}}
	if len(points) > 0 {
		out.State, out.Points = StateOK, points
	}
	var first *time.Time
	if err := s.pool.QueryRow(ctx, firstDaySQL, businessID).Scan(&first); err != nil {
		return CashPosition{}, fmt.Errorf("cash position first day: %w", err)
	}
	if first != nil {
		text := first.UTC().Format(dateLayout)
		out.FirstDay = &text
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
